package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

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
			{"name":"qwen2.5:7b","size":4,"details":{"parameter_size":"7.6B","quantization_level":"Q4_K_M"},"capabilities":["completion","vision"]},
			{"name":"buyuk:cloud","size":1},
			{"name":"uzak","size":1,"remote_host":"https://ollama.com"}]}`)
	}})
	got, err := c.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := engine.Model{Name: "qwen2.5:7b", SizeBytes: 4, Parameters: "7.6B", Quantization: "Q4_K_M", Vision: true}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("beklenmeyen modeller: %+v", got)
	}
}

func TestChatStreamsTextAndSendsContextSize(t *testing.T) {
	var sent struct {
		Model    string
		Messages []struct{ Images []string }
		Stream   bool
		Options  map[string]int
	}
	c := fake(t, "0.35.0", map[string]http.HandlerFunc{"/api/chat": func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		fmt.Fprintln(w, `{"message":{"content":"Mer"},"done":false}`)
		fmt.Fprintln(w, `{"message":{"content":"haba"},"done":false}`)
		fmt.Fprintln(w, `{"message":{"content":""},"done":true,"done_reason":"length","prompt_eval_count":5,"eval_count":2,"load_duration":9000000000,"eval_duration":40000000}`)
	}})
	var text string
	res, err := c.Chat(context.Background(), engine.ChatRequest{Model: "m", ContextTokens: 8192, MaxTokens: 100,
		Messages: []engine.Message{{Role: "user", Content: "a", Images: [][]byte{[]byte("abc")}}}}, func(s string) { text += s })
	if err != nil || text != "Merhaba" {
		t.Fatalf("metin=%q hata=%v", text, err)
	}
	if !reflect.DeepEqual(res, engine.Result{PromptTokens: 5, OutputTokens: 2, Truncated: true, Generation: 40 * time.Millisecond}) {
		t.Fatalf("sonuç: %+v", res)
	}
	if len(sent.Messages) != 1 || len(sent.Messages[0].Images) != 1 || sent.Messages[0].Images[0] != "YWJj" {
		t.Fatalf("görsel: %+v", sent.Messages)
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

func TestPullStreamsProgressAndReportsErrors(t *testing.T) {
	reply := `{"status":"pulling manifest"}
{"status":"pulling a","digest":"sha256:a","total":10,"completed":4}
{"status":"success"}`
	c := fake(t, "0.40.0", map[string]http.HandlerFunc{"/api/pull": func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, reply) }})
	var got []engine.PullProgress
	on := func(p engine.PullProgress) { got = append(got, p) }
	if err := c.Pull(context.Background(), "m", on); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (engine.PullProgress{Digest: "sha256:a", Total: 10, Completed: 4}) {
		t.Fatalf("%+v", got)
	}
	reply = `{"error":"pull model manifest: file does not exist"}`
	if err := c.Pull(context.Background(), "yok", on); !errors.Is(err, engine.ErrModelNotFound) {
		t.Fatalf("olmayan model: %v", err)
	}
	reply = `{"status":"pulling manifest"}`
	if err := c.Pull(context.Background(), "m", on); err == nil {
		t.Fatal("success gelmeden biten indirme başarılı sayıldı")
	}
}

func TestDeleteSendsModelName(t *testing.T) {
	var method string
	var sent struct{ Model string }
	c := fake(t, "0.40.0", map[string]http.HandlerFunc{"/api/delete": func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		_ = json.NewDecoder(r.Body).Decode(&sent)
	}})
	if err := c.Delete(context.Background(), "m:1"); err != nil || method != "DELETE" || sent.Model != "m:1" {
		t.Fatalf("%s %+v %v", method, sent, err)
	}
}

func TestLoadedLoadAndUnload(t *testing.T) {
	var sent []map[string]any
	c := fake(t, "0.40.0", map[string]http.HandlerFunc{
		"/api/ps": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"models":[{"name":"m","size":10,"size_vram":7}]}`)
		},
		"/api/generate": func(w http.ResponseWriter, r *http.Request) {
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			sent = append(sent, b)
			fmt.Fprint(w, `{"done":true}`)
		},
	})
	got, err := c.Loaded(context.Background())
	if err != nil || len(got) != 1 || got[0] != (engine.LoadedModel{Name: "m", Size: 10, OnGPU: 7}) {
		t.Fatalf("%+v %v", got, err)
	}
	if err := c.Load(context.Background(), "m", 8192); err != nil {
		t.Fatal(err)
	}
	if err := c.Unload(context.Background(), "m"); err != nil {
		t.Fatal(err)
	}
	// Bağlam boyutu sohbettekiyle aynı olmazsa motor modeli yeniden yükler.
	if sent[0]["options"].(map[string]any)["num_ctx"] != 8192.0 || sent[1]["keep_alive"] != 0.0 {
		t.Fatalf("%v", sent)
	}
}

func TestChatSendsToolsAndReturnsCalls(t *testing.T) {
	var sent struct {
		Tools []struct {
			Type     string
			Function struct{ Name string }
		}
		Messages []struct {
			Role     string
			ToolName string `json:"tool_name"`
			Calls    []struct {
				Function struct {
					Name      string
					Arguments map[string]any
				}
			} `json:"tool_calls"`
		}
	}
	c := fake(t, "0.40.25", map[string]http.HandlerFunc{"/api/chat": func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&sent)
		fmt.Fprintln(w, `{"message":{"content":"","tool_calls":[{"function":{"index":0,"name":"calculate","arguments":{"expression":"1+1"}}}]},"done":false}`)
		fmt.Fprintln(w, `{"message":{"content":"","tool_calls":[{"function":{"name":"current_time"}}]},"done":false}`)
		fmt.Fprintln(w, `{"message":{"content":""},"done":true,"done_reason":"stop"}`)
	}})
	res, err := c.Chat(context.Background(), engine.ChatRequest{Model: "m",
		Tools: []engine.ToolSpec{{Name: "calculate", Description: "x", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Messages: []engine.Message{{Role: "user", Content: "a"},
			{Role: "assistant", Calls: []engine.ToolCall{{Name: "calculate", Arguments: json.RawMessage(`{"expression":"2"}`)}}},
			{Role: "tool", Tool: "calculate", Content: "2"}}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Calls) != 2 || string(res.Calls[0].Arguments) != `{"expression":"1+1"}` || string(res.Calls[1].Arguments) != "{}" {
		t.Fatalf("%+v", res.Calls)
	}
	if len(sent.Tools) != 1 || sent.Tools[0].Type != "function" || sent.Tools[0].Function.Name != "calculate" ||
		sent.Messages[1].Calls[0].Function.Arguments["expression"] != "2" || sent.Messages[2].ToolName != "calculate" {
		t.Fatalf("%+v", sent)
	}
}

func TestContextReadsModelFile(t *testing.T) {
	for _, c := range []struct {
		info string
		want engine.ContextInfo
	}{
		{`{"general.architecture":"qwen2","qwen2.attention.head_count":28,"qwen2.attention.head_count_kv":4,"qwen2.block_count":28,"qwen2.context_length":32768,"qwen2.embedding_length":3584}`, engine.ContextInfo{Max: 32768, TokenBytes: 57344}},
		{`{"general.architecture":"q","q.attention.head_count":32,"q.attention.head_count_kv":8,"q.attention.key_length":128,"q.attention.value_length":128,"q.block_count":36,"q.context_length":262144,"q.vision.block_count":2}`, engine.ContextInfo{Max: 262144, TokenBytes: 147456}},
		{`{"general.architecture":"h","h.attention.head_count":4,"h.attention.head_count_kv":[0,2,2],"h.attention.key_length":10,"h.block_count":3,"h.context_length":100}`, engine.ContextInfo{Max: 100, TokenBytes: 160}},
		{`{"general.architecture":"x","x.context_length":4096}`, engine.ContextInfo{Max: 4096}},
		{`{}`, engine.ContextInfo{}},
	} {
		e := fake(t, "0.40.25", map[string]http.HandlerFunc{"/api/show": func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"model_info":%s}`, c.info) }})
		if got, err := e.Context(context.Background(), "m"); err != nil || got != c.want {
			t.Errorf("%s: %+v %v", c.info, got, err)
		}
	}
}
