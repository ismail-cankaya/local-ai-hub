package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testWeb() fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte("<title>hub</title>")}, "assets/a.js": {Data: []byte("1")}}
}

func do(h http.Handler, method, path string, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:7410"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHealthReportsVersion(t *testing.T) {
	w := do(New(Options{Version: "1.0.0", Web: testWeb()}), "GET", "/api/v1/health", "", nil)
	var got struct{ Status, Version string }
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		t.Fatalf("kod=%d hata=%v", w.Code, err)
	}
	if got.Status != "ok" || got.Version != "1.0.0" {
		t.Fatalf("beklenmeyen cevap: %+v", got)
	}
}

func TestRejectsForeignHostAndOrigin(t *testing.T) {
	h := New(Options{Web: testWeb()})
	cases := map[string]func(*http.Request){
		"host":       func(r *http.Request) { r.Host = "evil.example:7410" },
		"origin":     func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"port":       func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:9999") },
		"null":       func(r *http.Request) { r.Header.Set("Origin", "null") },
		"cross-site": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
	}
	for name, edit := range cases {
		if w := do(h, "GET", "/api/v1/health", "", edit); w.Code != http.StatusForbidden {
			t.Errorf("%s: kod=%d", name, w.Code)
		}
	}
	for _, host := range []string{"127.0.0.1:7410", "localhost:7410"} {
		w := do(h, "GET", "/api/v1/health", "", func(r *http.Request) {
			r.Host = host
			r.Header.Set("Origin", "http://"+host)
			r.Header.Set("Sec-Fetch-Site", "same-origin")
		})
		if w.Code != 200 {
			t.Errorf("%s: kod=%d", host, w.Code)
		}
	}
}

func TestPostRequiresJSON(t *testing.T) {
	w := do(New(Options{Web: testWeb()}), "POST", "/api/v1/chats", "a=1", func(r *http.Request) {
		r.Header.Set("Content-Type", "text/plain")
	})
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("kod=%d", w.Code)
	}
}

func TestServesWebWithFallbackAndSecurityHeaders(t *testing.T) {
	h := New(Options{Web: testWeb()})
	for _, path := range []string{"/", "/chats/abc"} {
		w := do(h, "GET", path, "", nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "hub") {
			t.Errorf("%s: kod=%d", path, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s: CSP yok", path)
		}
	}
	if w := do(h, "GET", "/assets/a.js", "", nil); w.Body.String() != "1" {
		t.Errorf("dosya sunulmadı: %q", w.Body.String())
	}
	if w := do(h, "GET", "/assets/yok.js", "", nil); w.Code != 404 {
		t.Errorf("eksik dosya: kod=%d", w.Code)
	}
	if w := do(h, "GET", "/api/v1/yok", "", nil); w.Code != 404 || !strings.Contains(w.Body.String(), "not_found") {
		t.Errorf("eksik uç: kod=%d %s", w.Code, w.Body.String())
	}
}

func TestManifestIsServedWithItsType(t *testing.T) {
	web := testWeb()
	web["manifest.webmanifest"] = &fstest.MapFile{Data: []byte("{}")}
	w := do(New(Options{Web: web}), "GET", "/manifest.webmanifest", "", nil)
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/manifest+json") {
		t.Fatalf("tür: %q", got)
	}
}
