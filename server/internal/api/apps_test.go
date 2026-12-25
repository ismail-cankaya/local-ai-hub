package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

// appEngine isteği saklar ve araç verildiyse onu çağırır.
type appEngine struct {
	echoEngine
	got  *engine.ChatRequest
	hold chan struct{} // doluysa cevap kapanana dek bekler
}

func (appEngine) Models(context.Context) ([]engine.Model, error) {
	return []engine.Model{{Name: "m", Tools: true}, {Name: "gören", Vision: true}, {Name: "vektör:latest", Embedding: true}}, nil
}

func (e appEngine) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	*e.got = r
	if e.hold != nil {
		select {
		case <-e.hold:
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		}
	}
	if len(r.Tools) > 0 && r.Messages[len(r.Messages)-1].Role != "tool" {
		return engine.Result{PromptTokens: 3, OutputTokens: 2, Calls: []engine.ToolCall{{Name: r.Tools[0].Name, Arguments: json.RawMessage(`{"a":1}`)}}}, nil
	}
	on("mer")
	on("haba")
	return engine.Result{PromptTokens: 5, OutputTokens: 2}, nil
}

func (appEngine) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{1, float32(i)}
	}
	return out, nil
}

func withKey(token string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Host = "host.docker.internal:7410"
	}
}

func (x *house) app(settings string) (id, token string) {
	x.Helper()
	made := call(x.T, x.h, "POST", "/api/v1/apps", settings, 200)
	return made["apps"].([]any)[0].(map[string]any)["id"].(string), made["token"].(string)
}

func (x *house) v1(token, method, path, body string, want int) map[string]any {
	x.Helper()
	w := do(x.h, method, path, body, withKey(token))
	if w.Code != want {
		x.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func TestChatCompletions(t *testing.T) {
	var got engine.ChatRequest
	x := newHouse(t, appEngine{got: &got})
	_, key := x.app(`{"name":"DavetKart"}`)
	const chat = "/v1/chat/completions"

	out := x.v1(key, "POST", chat, `{"model":"m","messages":[{"role":"developer","content":"kısa yaz"},{"role":"user","content":[{"type":"text","text":"selam"}]}],"temperature":0,"top_p":0.5,"seed":7,"stop":"son","max_tokens":50,"response_format":{"type":"json_object"},"bilinmeyen":1}`, 200)
	choice := out["choices"].([]any)[0].(map[string]any)
	if choice["message"].(map[string]any)["content"] != "merhaba" || choice["finish_reason"] != "stop" || out["usage"].(map[string]any)["total_tokens"] != 7.0 {
		t.Fatal(out)
	}
	if got.Messages[0].Role != "system" || got.Messages[1].Content != "selam" || *got.Temperature != 0 || *got.TopP != 0.5 || *got.Seed != 7 || got.Stop[0] != "son" || got.MaxTokens != 50 || string(got.Format) != `"json"` || got.ContextTokens != 8192 {
		t.Fatalf("%+v", got)
	}

	// Araç turu: çağrı kimliğiyle geri gelen sonuç doğru araca bağlanır.
	tools := `"tools":[{"type":"function","function":{"name":"topla","parameters":{"type":"object"}}}]`
	out = x.v1(key, "POST", chat, `{"model":"m","messages":[{"role":"user","content":"1+1"}],`+tools+`}`, 200)
	choice = out["choices"].([]any)[0].(map[string]any)
	made := choice["message"].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)
	if choice["finish_reason"] != "tool_calls" || made["function"].(map[string]any)["arguments"] != `{"a":1}` {
		t.Fatal(out)
	}
	back, _ := json.Marshal(choice["message"])
	x.v1(key, "POST", chat, `{"model":"m","messages":[{"role":"user","content":"1+1"},`+string(back)+`,{"role":"tool","tool_call_id":"`+made["id"].(string)+`","content":"2"}],`+tools+`}`, 200)
	if last := got.Messages[2]; last.Tool != "topla" || last.Content != "2" || got.Messages[1].Calls[0].Name != "topla" {
		t.Fatalf("%+v", got.Messages)
	}

	image := `{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,` + pngBase64(t, 4, 4) + `"}}]}`
	x.v1(key, "POST", chat, `{"model":"gören","messages":[`+image+`]}`, 200)
	if len(got.Messages[0].Images) != 1 {
		t.Fatal("görsel gitmedi")
	}

	got = engine.ChatRequest{}
	for name, body := range map[string]string{
		"internet adresi":  `{"model":"gören","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"http://169.254.169.254/x"}}]}]}`,
		"görmeyen model":   `{"model":"m","messages":[` + image + `]}`,
		"iki cevap":        `{"model":"m","n":2,"messages":[{"role":"user","content":"x"}]}`,
		"zorunlu araç":     `{"model":"m","tool_choice":"required","messages":[{"role":"user","content":"x"}],` + tools + `}`,
		"araçsız model":    `{"model":"gören","messages":[{"role":"user","content":"x"}],` + tools + `}`,
		"boş":              `{"model":"m","messages":[]}`,
		"yabancı rol":      `{"model":"m","messages":[{"role":"x","content":"x"}]}`,
		"sahipsiz sonuç":   `{"model":"m","messages":[{"role":"tool","tool_call_id":"yok","content":"x"}]}`,
		"vektör modeli":    `{"model":"vektör","messages":[{"role":"user","content":"x"}]}`,
		"bozuk JSON":       `{"model":`,
		"bağlama sığmayan": `{"model":"m","messages":[{"role":"user","content":"` + strings.Repeat("uzun ", 6000) + `"}]}`,
	} {
		if e := x.v1(key, "POST", chat, body, 400)["error"].(map[string]any); e["message"] == "" || e["type"] != "invalid_request_error" {
			t.Errorf("%s: %v", name, e)
		}
	}
	if got.Model != "" {
		t.Fatal("reddedilen istek modele gitti")
	}
	if e := x.v1(key, "POST", chat, `{"model":"yok","messages":[{"role":"user","content":"x"}]}`, 404)["error"].(map[string]any); e["code"] != "model_not_found" {
		t.Fatal(e)
	}
}

func TestStreamedCompletion(t *testing.T) {
	var got engine.ChatRequest
	x := newHouse(t, appEngine{got: &got})
	_, key := x.app(`{"name":"a"}`)
	read := func(body string) (text string, last map[string]any, raw string) {
		w := do(x.h, "POST", "/v1/chat/completions", body, withKey(key))
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/event-stream; charset=utf-8" || !strings.HasSuffix(w.Body.String(), "data: [DONE]\n\n") {
			t.Fatal(w.Code, w.Body)
		}
		for line := range strings.Lines(w.Body.String()) {
			data, ok := strings.CutPrefix(strings.TrimSpace(line), "data: ")
			if !ok || data == "[DONE]" {
				continue
			}
			last = nil
			if err := json.Unmarshal([]byte(data), &last); err != nil {
				t.Fatal(err)
			}
			if c := last["choices"].([]any); len(c) > 0 {
				piece, _ := c[0].(map[string]any)["delta"].(map[string]any)["content"].(string)
				text += piece
			}
		}
		return text, last, w.Body.String()
	}
	text, last, _ := read(`{"model":"m","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"x"}]}`)
	if text != "merhaba" || last["usage"].(map[string]any)["completion_tokens"] != 2.0 {
		t.Fatal(text, last)
	}
	if _, _, raw := read(`{"model":"m","stream":true,"messages":[{"role":"user","content":"x"}],"tools":[{"type":"function","function":{"name":"topla"}}]}`); !strings.Contains(raw, `"index":0,"id":"call_`) || !strings.Contains(raw, `"finish_reason":"tool_calls"`) {
		t.Fatal(raw)
	}
}

func TestEmbeddings(t *testing.T) {
	x := newHouse(t, appEngine{got: new(engine.ChatRequest)})
	_, key := x.app(`{"name":"a"}`)
	out := x.v1(key, "POST", "/v1/embeddings", `{"model":"vektör","input":["a","b"]}`, 200)["data"].([]any)
	if len(out) != 2 || out[1].(map[string]any)["embedding"].([]any)[1] != 1.0 {
		t.Fatal(out)
	}
	coded := x.v1(key, "POST", "/v1/embeddings", `{"model":"vektör","input":"a","encoding_format":"base64"}`, 200)["data"].([]any)[0].(map[string]any)["embedding"].(string)
	if raw, _ := base64.StdEncoding.DecodeString(coded); len(raw) != 8 {
		t.Fatal(coded)
	}
	x.v1(key, "POST", "/v1/embeddings", `{"model":"m","input":"a"}`, 400)
}

func TestOnlyALiveKeyOpensTheAPI(t *testing.T) {
	x := newHouse(t, appEngine{got: new(engine.ChatRequest)})
	id, key := x.app(`{"name":"a","models":["m"],"dailyLimit":2}`)
	_, cookie := x.join(`{"name":"Can","role":"member"}`)
	// Bilgisayarın kendisi ya da eşleşmiş cihaz olmak yetmez.
	for name, edit := range map[string]func(*http.Request){
		"anahtarsız": nil, "cihaz": fromRemote(cookie), "yanlış": withKey("hub-YOK"), "boş": withKey(""),
		"kapalı uzak ad": func(r *http.Request) { withKey(key)(r); r.Header.Set("X-Forwarded-For", "1.2.3.4") },
		"genel internet": func(r *http.Request) {
			withKey(key)(r)
			r.Host = remoteName
			r.Header.Set("Tailscale-Funnel-Request", "?1")
		},
	} {
		for _, path := range []string{"/v1/models", "/mcp"} {
			if w := do(x.h, "GET", path, "", edit); w.Code != 401 && w.Code != 403 {
				t.Errorf("%s: %s %d", name, path, w.Code)
			}
		}
	}
	if w := do(x.h, "GET", "/v1/models", "", func(r *http.Request) { withKey(key)(r); fromRemote("")(r) }); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal(w.Code, w.Header())
	}
	// Anahtar uygulamanın kendi uçlarını açmaz.
	if w := do(x.h, "GET", "/api/v1/chats", "", func(r *http.Request) { withKey(key)(r); fromRemote("")(r) }); w.Code != 401 {
		t.Fatal(w.Code)
	}

	if list := x.v1(key, "GET", "/v1/models", "", 200)["data"].([]any); len(list) != 1 {
		t.Fatal(list)
	}
	x.v1(key, "GET", "/v1/models/m", "", 200)
	const body = `{"model":"m","messages":[{"role":"user","content":"GİZLİ SORU"}]}`
	x.v1(key, "POST", "/v1/chat/completions", strings.Replace(body, `"m"`, `"gören"`, 1), 404)
	x.v1(key, "POST", "/v1/chat/completions", body, 200)
	x.v1(key, "POST", "/v1/chat/completions", body, 200)
	if e := x.v1(key, "POST", "/v1/chat/completions", body, 429)["error"].(map[string]any); e["code"] != "daily_limit" {
		t.Fatal(e)
	}
	calls := call(t, x.h, "GET", "/api/v1/apps/"+id+"/calls", "", 200)["calls"].([]any)
	if len(calls) != 2 || calls[0].(map[string]any)["promptTokens"] != 5.0 {
		t.Fatal(calls)
	}
	if left := x.leftovers("GİZLİ SORU", key); left != "" {
		t.Fatal("kayıtta kaldı: " + left)
	}
	if list := call(t, x.h, "GET", "/api/v1/apps", "", 200); list["token"] != nil || list["apps"].([]any)[0].(map[string]any)["today"] != 2.0 {
		t.Fatal(list)
	}
	call(t, x.h, "DELETE", "/api/v1/apps/"+id, `{}`, 200)
	x.v1(key, "GET", "/v1/models", "", 401)
}

func TestOneAppCannotFillTheQueue(t *testing.T) {
	hold := make(chan struct{})
	x := newHouse(t, appEngine{got: new(engine.ChatRequest), hold: hold})
	_, key := x.app(`{"name":"a"}`)
	const body = `{"model":"m","messages":[{"role":"user","content":"x"}]}`
	codes := make(chan int, 6)
	for range 6 {
		go func() { codes <- do(x.h, "POST", "/v1/chat/completions", body, withKey(key)).Code }()
	}
	if a, b := <-codes, <-codes; a != 429 || b != 429 {
		t.Fatal(a, b)
	}
	close(hold)
	for range 4 {
		if c := <-codes; c != 200 {
			t.Fatal(c)
		}
	}
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPServesOnlyTheChosenPools(t *testing.T) {
	x := newHouse(t, appEngine{got: new(engine.ChatRequest)})
	add := func(name, text string) (pool, file string) {
		pool = idIn(call(t, x.h, "POST", "/api/v1/collections", `{"name":"`+name+`"}`, 200), "collection")
		call(t, x.h, "POST", "/api/v1/collections/"+pool+"/files", `{"name":"`+name+`.txt","data":"`+base64.StdEncoding.EncodeToString([]byte(text))+`"}`, 200)
		items := call(t, x.h, "GET", "/api/v1/collections/"+pool, "", 200)["items"].([]any)
		return pool, items[0].(map[string]any)["fileId"].(string)
	}
	shown, file := add("Ders", "Fotosentez kloroplastta olur.")
	hidden, secret := add("Günlük", "Fotosentez konusunu sevmiyorum.")
	id, key := x.app(`{"name":"a","pools":["` + shown + `"]}`)

	srv := httptest.NewServer(x.h)
	defer srv.Close()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{key}}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ask := func(tool string, args map[string]any) (string, bool) {
		t.Helper()
		res, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res)
		return string(raw), !res.IsError
	}
	if out, ok := ask("list_pools", nil); !ok || !strings.Contains(out, "Ders") || strings.Contains(out, "Günlük") {
		t.Fatal(out)
	}
	if out, ok := ask("search_knowledge", map[string]any{"query": "fotosentez"}); !ok || !strings.Contains(out, "kloroplast") || strings.Contains(out, "sevmiyorum") {
		t.Fatal(out)
	}
	if out, ok := ask("read_document", map[string]any{"fileId": file}); !ok || !strings.Contains(out, "kloroplast") {
		t.Fatal(out)
	}
	if out, ok := ask("search_knowledge", map[string]any{"query": "fotosentez", "pool": hidden}); ok {
		t.Fatal(out)
	}
	if out, ok := ask("read_document", map[string]any{"fileId": secret}); ok {
		t.Fatal(out)
	}
	call(t, x.h, "POST", "/api/v1/apps", `{"id":"`+id+`","name":"a","pools":[]}`, 200)
	if out, ok := ask("search_knowledge", map[string]any{"query": "fotosentez"}); ok {
		t.Fatal(out)
	}
	call(t, x.h, "POST", "/api/v1/apps", `{"name":"a","pools":["yok"]}`, 404)
}
