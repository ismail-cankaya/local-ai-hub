package bridge

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

// Vektörler remote-control deposundan kopyalandı (361b891).
func TestCheckNumberMatchesTheProtocol(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.json")
	if len(files) != 3 {
		t.Fatal(files)
	}
	bytes := func(s string) []byte { b, _ := hex.DecodeString(s); return b }
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		var v struct{ Na, Nc, Fingerprint, ClientID, Commitment, SAS string }
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		if got := checkNumber(bytes(v.Na), bytes(v.Nc), bytes(v.Fingerprint), v.ClientID); got != v.SAS {
			t.Errorf("%s: %s, beklenen %s", f, got, v.SAS)
		}
		if got := hex.EncodeToString(commitment(bytes(v.Na))); got != v.Commitment {
			t.Errorf("%s: %s", f, got)
		}
	}
}

// agent protokolün kullandığımız bölümünü konuşan sahte ajandır.
type agent struct {
	*httptest.Server
	mu     sync.Mutex
	calls  []string
	fail   map[string]string // metot → hata kodu
	token  string
	refuse bool // eşleşme ajanda reddedilir
	lie    bool // taahhüt tutmaz
	check  string
}

func newAgent(t *testing.T) *agent {
	a := &agent{fail: map[string]string{}, token: "anahtar"}
	a.Server = httptest.NewTLSServer(http.HandlerFunc(a.serve))
	t.Cleanup(a.Close)
	return a
}

func (a *agent) port() int { return a.Listener.Addr().(*net.TCPAddr).Port }

func (a *agent) seen() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return strings.Join(a.calls, "\n")
}

func (a *agent) serve(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce)
	client := ""
	for {
		var in struct {
			ID     int
			Method string
			Params map[string]any
		}
		if wsjson.Read(r.Context(), ws, &in) != nil {
			return
		}
		a.mu.Lock()
		line, _ := json.Marshal(in.Params)
		if in.Method != "hello" && !strings.HasPrefix(in.Method, "pairing.") {
			a.calls = append(a.calls, in.Method+" "+string(line))
		}
		fail := a.fail[in.Method]
		var out any = map[string]any{}
		switch in.Method {
		case "hello":
			client = in.Params["deviceId"].(string)
			out = map[string]any{"deviceName": "Masaüstü", "paired": in.Params["token"] == a.token && a.token != ""}
		case "pairing.begin":
			if in.Params["code"] != "123456" {
				fail = "unauthorized"
			}
			c := commitment(nonce)
			if a.lie {
				c = commitment(nonce[1:])
			}
			out = map[string]any{"commitment": base64.RawURLEncoding.EncodeToString(c)}
		case "pairing.reveal":
			theirs, _ := base64.RawURLEncoding.DecodeString(in.Params["nonce"].(string))
			f := sum(a.Certificate())
			a.check = checkNumber(nonce, theirs, f[:], client)
			out = map[string]any{"nonce": base64.RawURLEncoding.EncodeToString(nonce)}
		case "pairing.confirm":
			if a.refuse {
				fail = "unauthorized"
			}
			out = map[string]any{"token": a.token, "deviceId": "d", "deviceName": "Masaüstü"}
		case "audio.get":
			out = map[string]any{"volume": 40, "muted": false}
		case "audio.set":
			out = map[string]any{"volume": in.Params["volume"], "muted": false}
		case "media.get":
			out = map[string]any{"active": true, "title": "Gülpembe", "artist": "Barış Manço", "status": "playing"}
		case "app.list":
			out = map[string]any{"ready": len(a.calls) > 1, "apps": []map[string]any{{"id": "s", "name": "Spotify"}, {"id": "c1", "name": "Paint"}, {"id": "c2", "name": "Paint 3D"}, {"id": "v1", "name": "Visual Studio"}, {"id": "v2", "name": "Visual Studio Code"}}}
		}
		a.mu.Unlock()
		_ = wsjson.Write(r.Context(), ws, map[string]any{"event": "device.capabilitiesChanged", "data": map[string]any{}})
		if fail != "" {
			_ = wsjson.Write(r.Context(), ws, map[string]any{"id": in.ID, "error": map[string]any{"code": fail, "message": "x"}})
			continue
		}
		_ = wsjson.Write(r.Context(), ws, map[string]any{"id": in.ID, "result": out})
	}
}

func newBridge(t *testing.T) (*Bridge, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st, "t"), st
}

func pair(t *testing.T, b *Bridge, a *agent) {
	t.Helper()
	check, err := b.Pair(t.Context(), "123456", a.port())
	if err != nil {
		t.Fatal(err)
	}
	if check != a.check {
		t.Fatalf("iki ekranda ayrı sayı: %s, %s", check, a.check)
	}
	if err := b.Confirm(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestPairing(t *testing.T) {
	a := newAgent(t)
	b, st := newBridge(t)
	ctx := t.Context()
	if _, err := b.Pair(ctx, "000000", a.port()); !errors.Is(err, ErrCode) {
		t.Fatal(err)
	}
	if err := b.Confirm(ctx); !errors.Is(err, ErrCode) {
		t.Fatal(err)
	}
	a.lie = true
	if _, err := b.Pair(ctx, "123456", a.port()); err == nil {
		t.Fatal("tutmayan taahhüt kabul edildi")
	}
	a.lie, a.refuse = false, true
	if _, err := b.Pair(ctx, "123456", a.port()); err != nil {
		t.Fatal(err)
	}
	if err := b.Confirm(ctx); !errors.Is(err, ErrRefused) {
		t.Fatal(err)
	}
	if s, _ := b.State(ctx); s.Paired {
		t.Fatal("reddedilen eşleşme kaydedildi")
	}
	a.refuse = false
	pair(t, b, a)
	if s, err := b.State(ctx); err != nil || !s.Paired || s.Device != "Masaüstü" || s.Problem != "" {
		t.Fatal(s, err)
	}
	if raw, _ := st.Setting(ctx, settingsKey); raw == "" || strings.Contains(raw, a.token) {
		t.Fatal("anahtar açık yazıldı")
	}

	// Aynı kapıya başka bir program yerleşirse anahtar ona gönderilmez.
	l, _, _ := b.link(ctx)
	l.Fingerprint = make([]byte, 32)
	if _, err := dial(ctx, l.Port, l.Fingerprint); err == nil {
		t.Fatal("yabancı sertifika kabul edildi")
	}

	a.mu.Lock()
	a.token = "değişti"
	a.mu.Unlock()
	if s, _ := b.State(ctx); s.Problem != "bridge_removed" {
		t.Fatal(s)
	}
	a.Close()
	if s, _ := b.State(ctx); !s.Paired || s.Problem != "bridge_off" {
		t.Fatal(s)
	}
	if err := b.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	if s, _ := b.State(ctx); s.Paired {
		t.Fatal(s)
	}
}

func TestTools(t *testing.T) {
	a := newAgent(t)
	b, st := newBridge(t)
	box := tools.NewBox(st, b.Tools()...)
	owner := tools.Call{UserID: store.LocalUserID}
	count := func(c tools.Call) int { list, _ := box.Available(t.Context(), c); return len(list) }
	if count(owner) != 0 {
		t.Fatal("eşleşme yokken araç göründü")
	}
	pair(t, b, a)
	if count(owner) != 5 || count(tools.Call{UserID: "ayşe"}) != 0 {
		t.Fatal("araçlar yalnızca sahibe açılmalı")
	}
	run := func(name, args string) (string, error) {
		for _, x := range b.Tools() {
			if x.Name == name {
				r, err := x.Run(context.Background(), tools.Call{UserID: store.LocalUserID, Args: json.RawMessage(args)})
				return r.Text, err
			}
		}
		return "", errors.New("yok")
	}
	for _, c := range []struct{ tool, args, text, sent string }{
		{"pc_status", `{}`, "Ses düzeyi 40. Medya (çalıyor): Barış Manço - Gülpembe", "media.get {}"},
		{"pc_sound", `{"level":15}`, "Ses düzeyi 15.", `audio.set {"volume":15}`},
		{"pc_sound", `{"level":15,"mute":false}`, "", `audio.mute {"muted":false}`},
		{"pc_media", `{"action":"durdur"}`, "Yapıldı.", `media.control {"action":"pause"}`},
		{"pc_open_app", `{"name":"spotıfy"}`, "Spotify açılıyor.", `app.launch {"id":"s"}`},
		{"pc_open_app", `{"name":"paint"}`, "Paint açılıyor.", `app.launch {"id":"c1"}`},
		{"pc_open_app", `{"name":"visual"}`, "Visual Studio, Visual Studio Code", "app.list {}"},
		{"pc_open_app", `{"name":"calc.exe /c"}`, "yok", "app.list {}"},
		{"pc_power", `{"action":"uyut"}`, "Yapıldı.", "power.sleep {}"},
		{"pc_power", `{"action":"kilitle"}`, "Yapıldı.", "power.lock {}"},
	} {
		text, err := run(c.tool, c.args)
		if err != nil || !strings.Contains(text, c.text) || !strings.HasSuffix(a.seen(), c.sent) {
			t.Errorf("%s %s: %q %v\n%s", c.tool, c.args, text, err, a.seen())
		}
	}
	before := a.seen()
	for _, c := range [][2]string{{"pc_power", `{"action":"shutdown"}`}, {"pc_sound", `{}`}, {"pc_sound", `{"level":500}`}, {"pc_open_app", `{"name":" "}`}} {
		if _, err := run(c[0], c[1]); err == nil {
			t.Error(c, "kabul edildi")
		}
	}
	if a.seen() != before {
		t.Fatal("geçersiz girdi ajana gitti")
	}
	a.fail["media.control"] = "not_found"
	if _, err := run("pc_media", `{"action":"devam"}`); err == nil || err.Error() != "çalan medya yok" {
		t.Fatal(err)
	}
	a.Close()
	if _, err := run("pc_power", `{"action":"uyut"}`); !errors.Is(err, ErrOff) {
		t.Fatal(err)
	}
}
