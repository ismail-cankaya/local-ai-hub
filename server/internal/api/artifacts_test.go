package api

import (
	"bytes"
	"image"
	"image/color"
	gifenc "image/gif"
	"mime"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestArtifactFlow(t *testing.T) {
	h := chatServer(t, echoEngine{})
	chat := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	a := call(t, h, "POST", "/api/v1/artifacts", `{"chatId":"`+chat+`","title":"Sayfa","language":"html","content":"<h1>1</h1>"}`, 200)["artifact"].(map[string]any)
	path := "/api/v1/artifacts/" + a["id"].(string)
	got := call(t, h, "POST", path+"/versions", `{"base":1,"content":"<h1>2</h1>"}`, 200)
	if got["artifact"].(map[string]any)["version"] != 2.0 || len(got["versions"].([]any)) != 2 {
		t.Fatalf("%v", got)
	}
	if c := errorCode(call(t, h, "POST", path+"/versions", `{"base":1,"content":"x"}`, 409)); c != "artifact_changed" {
		t.Fatal(c)
	}
	if got := call(t, h, "GET", path+"/versions/1", ``, 200); got["version"].(map[string]any)["content"] != "<h1>1</h1>" {
		t.Fatalf("%v", got)
	}
	if c := errorCode(call(t, h, "POST", path+"/edit", `{"base":2,"from":9,"to":2,"request":"x","model":"m"}`, 400)); c != "bad_selection" {
		t.Fatal(c)
	}
	if got := call(t, h, "GET", "/api/v1/chats/"+chat+"/artifacts", ``, 200); len(got["artifacts"].([]any)) != 1 {
		t.Fatalf("%v", got)
	}

	open := func(dest, query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path+"/preview"+query, nil)
		r.Host = "127.0.0.1:7410"
		r.Header.Set("Sec-Fetch-Dest", dest)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := open("iframe", "?v=2")
	csp := w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || w.Body.String() != "<h1>2</h1>" || !strings.HasPrefix(csp, "sandbox allow-scripts;") || !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("%d %q %q", w.Code, w.Body, csp)
	}
	if w := open("document", "?v=2"); w.Code != 403 {
		t.Fatalf("önizleme sekmede açıldı: %d", w.Code)
	}
	call(t, h, "DELETE", path, `{}`, 200)
	call(t, h, "GET", path, ``, 404)
}

func TestArtifactExport(t *testing.T) {
	o, _ := fullOptions(t, echoEngine{}, 0)
	h, s := New(o), o.Store
	chat := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	add := func(language string) string {
		a := call(t, h, "POST", "/api/v1/artifacts", `{"chatId":"`+chat+`","title":"Çay: rapor","language":"`+language+`","content":"# Bir"}`, 200)["artifact"].(map[string]any)
		return "/api/v1/artifacts/" + a["id"].(string)
	}
	path := add("markdown")
	call(t, h, "POST", path+"/versions", `{"base":1,"content":"# İki"}`, 200)
	for format, start := range map[string]string{"docx": "PK", "pptx": "PK", "pdf": "%PDF <!doctype html>", "md": "# İki"} {
		w := do(h, "GET", path+"/export?format="+format, "", nil)
		_, params, _ := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
		if w.Code != 200 || !strings.HasPrefix(w.Body.String(), start) || params["filename"] != "Çay- rapor."+format {
			t.Fatal(format, w.Code, params)
		}
	}
	if w := do(h, "GET", path+"/export?v=1", "", nil); w.Body.String() != "# Bir" {
		t.Fatal(w.Body)
	}
	// Belgedeki görsel yalnızca sahibininse dosyaya girer.
	var gif bytes.Buffer
	_ = gifenc.Encode(&gif, image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.White}), nil)
	mine, err := s.AddImage(t.Context(), store.LocalUserID, "image/gif", 3, 2, gif.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	guest, err := s.SaveUser(t.Context(), store.User{Name: "Ayşe", Role: "guest"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.AddImage(t.Context(), guest.ID, "image/gif", 3, 2, gif.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	call(t, h, "POST", path+"/versions", `{"base":2,"content":"![a](/api/v1/images/`+mine.ID+`) ![b](/api/v1/images/`+other.ID+`) ![c](/api/v1/images/yok)"}`, 200)
	if page := do(h, "GET", path+"/export?format=pdf", "", nil).Body.String(); strings.Count(page, `<img src="data:image/png;base64,`) != 1 {
		t.Fatal(page)
	}
	for _, bad := range []string{path + "/export?format=exe", add("html") + "/export?format=docx"} {
		if c := errorCode(call(t, h, "GET", bad, ``, 400)); c != "bad_format" {
			t.Fatal(c)
		}
	}
}

func TestDiagramSourceCannotBreakOut(t *testing.T) {
	page := previewPage("mermaid", "graph TD; A-->B</pre><script>kotu()</script>")
	if strings.Contains(page, "<script>kotu") || !strings.Contains(page, "&lt;script&gt;kotu") {
		t.Fatal(page)
	}
}
