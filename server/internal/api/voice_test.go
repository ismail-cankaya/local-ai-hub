package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

// slowEngine ilk cümleden sonra bekletir.
type slowEngine struct {
	echoEngine
	more chan struct{}
}

func (e slowEngine) Chat(ctx context.Context, _ engine.ChatRequest, on func(string)) (engine.Result, error) {
	on("İlk cümle. İkinci")
	select {
	case <-e.more:
	case <-ctx.Done():
		return engine.Result{}, ctx.Err()
	}
	on(" cümle.")
	return engine.Result{}, nil
}

// installVoice seslendirme programı yerine test programını koyar; son argümanı ses diye döner.
func installVoice(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("FAKE_TTS", "1")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string][]byte{"sherpa/sherpa-onnx-offline-tts.exe": self, "voice-fettah/tokens.txt": nil, "voice-fettah/a.onnx": nil} {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("FAKE_SD") != "" && len(os.Args) > 2 && os.Args[1] == "--diffusion-model" {
		fakePicture(os.Args)
		return
	}
	if os.Getenv("FAKE_TTS") != "" && len(os.Args) > 2 && os.Args[len(os.Args)-2] == "--" {
		for _, a := range os.Args {
			if name, ok := strings.CutPrefix(a, "--output-filename="); ok {
				_ = os.WriteFile(name, []byte(os.Args[len(os.Args)-1]), 0o600)
			}
		}
		return
	}
	os.Exit(m.Run())
}

func TestAnswerIsReadBeforeItEnds(t *testing.T) {
	more := make(chan struct{})
	h, dir := chatServerIn(t, slowEngine{more: more}, 0)
	id := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	call(t, h, "POST", "/api/v1/chats/"+id+"/messages", `{"content":"a","model":"m"}`, 202)
	messages := call(t, h, "GET", "/api/v1/chats/"+id, "", 200)["messages"].([]any)
	path := "http://127.0.0.1:7410/api/v1/chats/" + id + "/messages/" + messages[1].(map[string]any)["id"].(string) + "/speech?n="
	get := func(n string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+n, nil))
		return w
	}
	if w := get("0"); w.Code != 409 || !strings.Contains(w.Body.String(), "voice_missing") {
		t.Fatal(w.Code, w.Body.String())
	}
	installVoice(t, filepath.Join(dir, "helpers"))
	if w := get("0"); w.Code != 200 || w.Header().Get("Content-Type") != "audio/wav" || w.Body.Len() == 0 {
		t.Fatal("cevap sürerken ilk cümle okunmadı:", w.Code, w.Body.String())
	}
	second := make(chan *httptest.ResponseRecorder)
	go func() { second <- get("1") }()
	select {
	case <-second:
		t.Fatal("yarım cümle okundu")
	case <-time.After(400 * time.Millisecond):
	}
	close(more)
	if w := <-second; w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := get("2"); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if got := call(t, h, "POST", "/api/v1/voice", `{"voice":"voice-fettah","speed":1.5}`, 200); got["speed"] != 1.5 || got["ready"] != true {
		t.Fatal(got)
	}
}
