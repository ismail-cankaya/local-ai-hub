package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const remoteName = "pc.tail1.ts.net"

func remoteServer(t *testing.T) (http.Handler, *access.Access) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a := access.New(s)
	if err := a.SetRemoteHost(context.Background(), remoteName); err != nil {
		t.Fatal(err)
	}
	return New(Options{Web: testWeb(), Store: s, Access: a}), a
}

func fromRemote(cookie string) func(*http.Request) {
	return func(r *http.Request) {
		r.Host = remoteName
		r.Header.Set("X-Forwarded-For", "100.64.0.9")
		r.Header.Set("Origin", "https://"+remoteName)
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
	}
}

func TestUnpairedDeviceSeesNoData(t *testing.T) {
	h, _ := remoteServer(t)
	for _, path := range []string{"/api/v1/chats", "/api/v1/models", "/api/v1/health", "/api/v1/system/resources", "/api/v1/evals", "/api/v1/runs/x/stream", "/api/v1/devices", "/api/v1/yok"} {
		if w := do(h, "GET", path, "", fromRemote("")); w.Code != 401 {
			t.Errorf("%s: kod=%d", path, w.Code)
		}
	}
	if w := do(h, "GET", "/", "", fromRemote("")); w.Code != 200 {
		t.Errorf("arayüz açılmadı: %d", w.Code)
	}
}

func TestPairingFlowOverRemote(t *testing.T) {
	h, _ := remoteServer(t)
	pairing := call(t, h, "POST", "/api/v1/pairing", `{}`, 200)
	code := pairing["code"].(string)
	if !strings.HasPrefix(pairing["url"].(string), "https://"+remoteName+"/pair#") || pairing["qr"].(map[string]any)["path"] == "" {
		t.Fatalf("%v", pairing)
	}
	w := do(h, "POST", "/api/v1/pairing/claim", `{"code":"`+code+`","name":"Telefon"}`, fromRemote(""))
	cookie := w.Header().Get("Set-Cookie")
	for _, part := range []string{"HttpOnly", "Secure", "SameSite=Strict"} {
		if w.Code != 200 || !strings.Contains(cookie, part) {
			t.Fatalf("kod=%d çerez=%q", w.Code, cookie)
		}
	}
	cookie, _, _ = strings.Cut(cookie, ";")
	if w := do(h, "GET", "/api/v1/chats", "", fromRemote(cookie)); w.Code != 200 {
		t.Fatalf("eşleşen cihaz giremedi: %d", w.Code)
	}
	// Eşleşmiş uzak cihaz yeni cihaz ekleyemez, erişim ayarını değiştiremez.
	for _, path := range []string{"/api/v1/pairing", "/api/v1/devices/revoke", "/api/v1/remote", "/api/v1/workspaces", "/api/v1/workspaces/x/apply", "/api/v1/workspace-env"} {
		if w := do(h, "POST", path, `{}`, fromRemote(cookie)); w.Code != 403 {
			t.Errorf("%s: kod=%d", path, w.Code)
		}
	}
	// Bilgisayardaki bir klasörü de izletemez.
	if w := do(h, "POST", "/api/v1/schedules", `{"kind":"folder","goal":"x","model":"m","minutes":5,"calls":5,"folder":"C:\\Users"}`, fromRemote(cookie)); w.Code != 403 {
		t.Errorf("klasör: kod=%d", w.Code)
	}
	devices := call(t, h, "GET", "/api/v1/devices", "", 200)["devices"].([]any)
	id, _ := json.Marshal(map[string]any{"id": devices[0].(map[string]any)["id"]})
	call(t, h, "POST", "/api/v1/devices/revoke", string(id), 200)
	if w := do(h, "GET", "/api/v1/chats", "", fromRemote(cookie)); w.Code != 401 {
		t.Fatalf("iptal edilen cihaz: %d", w.Code)
	}
}

func TestForwardedRequestCannotPretendToBeLocal(t *testing.T) {
	h, _ := remoteServer(t)
	for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Host", "Forwarded", "Tailscale-User-Login"} {
		w := do(h, "GET", "/api/v1/chats", "", func(r *http.Request) { r.Header.Set(name, "x") })
		if w.Code != 403 {
			t.Errorf("%s: kod=%d", name, w.Code)
		}
	}
}

func TestRemoteRequestRules(t *testing.T) {
	h, a := remoteServer(t)
	cases := map[string]func(*http.Request){
		"funnel":     func(r *http.Request) { fromRemote("")(r); r.Header.Set("Tailscale-Funnel-Request", "?1") },
		"http":       func(r *http.Request) { fromRemote("")(r); r.Header.Set("Origin", "http://"+remoteName) },
		"başka site": func(r *http.Request) { fromRemote("")(r); r.Header.Set("Origin", "https://evil.example") },
		"başka ad":   func(r *http.Request) { fromRemote("")(r); r.Host = "diger.tail1.ts.net" },
	}
	for name, edit := range cases {
		if w := do(h, "GET", "/api/v1/session", "", edit); w.Code != 403 {
			t.Errorf("%s: kod=%d", name, w.Code)
		}
	}
	_ = a.SetRemoteHost(context.Background(), "")
	if w := do(h, "GET", "/", "", fromRemote("")); w.Code != 403 {
		t.Errorf("kapalıyken erişildi: %d", w.Code)
	}
}

func TestSessionTellsWhoIsAsking(t *testing.T) {
	h, _ := remoteServer(t)
	if got := call(t, h, "GET", "/api/v1/session", "", 200); got["local"] != true || got["paired"] != true {
		t.Fatalf("%v", got)
	}
	w := do(h, "GET", "/api/v1/session", "", fromRemote(""))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"paired":false`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
