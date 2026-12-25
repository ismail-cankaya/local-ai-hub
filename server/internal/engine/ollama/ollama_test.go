package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

func fake(t *testing.T, version string, routes map[string]http.HandlerFunc) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"version":%q}`, version) })
	for p, h := range routes {
		mux.HandleFunc(p, h)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return New(srv.URL)
}

func TestModelsHidesCloudModels(t *testing.T) {
	c := fake(t, "0.40.25", map[string]http.HandlerFunc{"/api/tags": func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"models":[
			{"name":"qwen2.5:7b","size":4,"details":{"parameter_size":"7.6B","quantization_level":"Q4_K_M"}},
			{"name":"buyuk:cloud","size":1},
			{"name":"uzak","size":1,"remote_host":"https://ollama.com"}]}`)
	}})
	got, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := engine.Model{Name: "qwen2.5:7b", SizeBytes: 4, Parameters: "7.6B", Quantization: "Q4_K_M"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("beklenmeyen modeller: %+v", got)
	}
}

func TestChatStreamsTextAndSendsContextSize(t *testing.T) {
	var sent struct {
		Model   string
		Stream  bool
		Options map[string]int
	}
	c := fake(t, "0.35.0", map[string]http.HandlerFunc{"/api/chat": func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		fmt.Fprintln(w, `{"message":{"content":"Mer"},"done":false}`)
		fmt.Fprintln(w, `{"message":{"content":"haba"},"done":false}`)
		fmt.Fprintln(w, `{"message":{"content":""},"done":true,"done_reason":"length","prompt_eval_count":5,"eval_count":2}`)
	}})
	var text string
	res, err := c.Chat(context.Background(), engine.ChatRequest{Model: "m", ContextTokens: 8192, MaxTokens: 100}, func(s string) { text += s })
	if err != nil || text != "Merhaba" {
		t.Fatalf("metin=%q hata=%v", text, err)
	}
	if res != (engine.Result{PromptTokens: 5, OutputTokens: 2, Truncated: true}) {
		t.Fatalf("sonuç: %+v", res)
	}
	if sent.Model != "m" || !sent.Stream || sent.Options["num_ctx"] != 8192 || sent.Options["num_predict"] != 100 {
		t.Fatalf("istek: %+v", sent)
	}
}

func TestChatErrors(t *testing.T) {
	body := func(code int, s string) map[string]http.HandlerFunc {
		return map[string]http.HandlerFunc{"/api/chat": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			fmt.Fprintln(w, s)
		}}
	}
	chat := func(c *Client) error {
		_, err := c.Chat(context.Background(), engine.ChatRequest{Model: "m"}, func(string) {})
		return err
	}
	if err := chat(fake(t, "0.40.0", body(404, `{"error":"model 'm' not found"}`))); !errors.Is(err, engine.ErrModelNotFound) {
		t.Errorf("404: %v", err)
	}
	if err := chat(fake(t, "0.34.9", nil)); !errors.Is(err, engine.ErrOutdated) {
		t.Errorf("eski sürüm: %v", err)
	}
	if err := chat(fake(t, "0.40.0", body(200, `{"error":"out of memory"}`))); err == nil {
		t.Error("akıştaki hata yutuldu")
	}
	if err := chat(fake(t, "0.40.0", body(200, `{"message":{"content":"yarım"},"done":false}`))); err == nil {
		t.Error("done gelmeden biten akış başarılı sayıldı")
	}
	if err := chat(New("http://127.0.0.1:1")); !errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("kapalı motor: %v", err)
	}
}
