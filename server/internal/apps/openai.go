package apps

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
)

const (
	imageTokens = 1000 // görselin bağlamda tuttuğu yerin kaba payı
	minReply    = 256
	maxInputs   = 256
)

// texts metni ya da metin dizisini okur.
type texts []string

func (t *texts) UnmarshalJSON(raw []byte) error {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		*t = texts{one}
		return nil
	}
	if json.Unmarshal(raw, (*[]string)(t)) != nil {
		return bad("Metin ya da metin dizisi bekleniyordu.")
	}
	return nil
}

type part struct {
	Type     string
	Text     string
	ImageURL struct{ URL string } `json:"image_url"`
}

type toolCall struct {
	Index    *int   `json:"index,omitempty"` // yalnızca akışta
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type chatRequest struct {
	Model    string
	Messages []struct {
		Role       string
		Content    json.RawMessage
		ToolCalls  []toolCall `json:"tool_calls"`
		ToolCallID string     `json:"tool_call_id"`
	}
	Stream        bool
	StreamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
	MaxTokens           int `json:"max_tokens"`
	MaxCompletionTokens int `json:"max_completion_tokens"`
	Temperature         *float64
	TopP                *float64 `json:"top_p"`
	Seed                *int
	Stop                texts
	N                   *int
	Logprobs            bool
	Tools               []struct {
		Type     string
		Function engine.ToolSpec
	}
	ToolChoice     json.RawMessage `json:"tool_choice"`
	ResponseFormat struct {
		Type       string
		JSONSchema struct{ Schema json.RawMessage } `json:"json_schema"`
	} `json:"response_format"`
}

// translate isteği motorun diline çevirir; karşılığı olmayan her şeyi reddeder.
func (in chatRequest) translate(m engine.Model, contextTokens int) (engine.ChatRequest, error) {
	out := engine.ChatRequest{Model: m.Name, ContextTokens: contextTokens, Temperature: in.Temperature, TopP: in.TopP, Seed: in.Seed, Stop: in.Stop}
	if m.Embedding {
		return out, bad("Bu model sohbet edemez, yalnızca embeddings ucunda çalışır.")
	}
	if in.N != nil && *in.N != 1 {
		return out, bad("n yalnızca 1 olabilir.")
	}
	if in.Logprobs {
		return out, bad("logprobs desteklenmiyor.")
	}
	if len(in.Messages) == 0 {
		return out, bad("messages boş.")
	}
	used := 0
	called := map[string]string{} // çağrı kimliği → araç
	for i, x := range in.Messages {
		msg := engine.Message{Role: x.Role}
		switch x.Role {
		case "system", "user", "assistant", "tool":
		case "developer":
			msg.Role = "system"
		default:
			return out, bad(fmt.Sprintf("messages[%d]: bilinmeyen role: %q", i, x.Role))
		}
		text, images, err := contentOf(x.Content)
		if err != nil {
			return out, fmt.Errorf("messages[%d]: %w", i, err)
		}
		if len(images) > 0 && !m.Vision {
			return out, bad("Bu model görsel okuyamaz.")
		}
		msg.Content, msg.Images = text, images
		for _, c := range x.ToolCalls {
			args := json.RawMessage(c.Function.Arguments)
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			if !json.Valid(args) || args[0] != '{' {
				return out, bad(fmt.Sprintf("messages[%d]: araç girdisi JSON nesnesi değil.", i))
			}
			called[c.ID] = c.Function.Name
			msg.Calls = append(msg.Calls, engine.ToolCall{Name: c.Function.Name, Arguments: args})
			used += runs.EstimateTokens(string(args))
		}
		if x.Role == "tool" {
			if msg.Tool = called[x.ToolCallID]; msg.Tool == "" {
				return out, bad(fmt.Sprintf("messages[%d]: tool_call_id önceki bir çağrıyı göstermiyor.", i))
			}
		}
		used += runs.EstimateTokens(text) + len(images)*imageTokens
		out.Messages = append(out.Messages, msg)
	}
	if choice := string(bytes.TrimSpace(in.ToolChoice)); choice != `"none"` && len(in.Tools) > 0 {
		if choice != "" && choice != "null" && choice != `"auto"` {
			return out, bad(`tool_choice yalnızca "auto" ya da "none" olabilir.`)
		}
		if !m.Tools {
			return out, bad("Bu model araç çağıramaz.")
		}
		for _, t := range in.Tools {
			if t.Type != "function" || t.Function.Name == "" {
				return out, bad("tools yalnızca adı olan function türünü alır.")
			}
			if len(t.Function.Parameters) == 0 {
				t.Function.Parameters = json.RawMessage(`{"type":"object","properties":{}}`)
			}
			used += runs.EstimateTokens(t.Function.Name + t.Function.Description + string(t.Function.Parameters))
			out.Tools = append(out.Tools, t.Function)
		}
	}
	switch in.ResponseFormat.Type {
	case "", "text":
	case "json_object":
		out.Format = json.RawMessage(`"json"`)
	case "json_schema":
		if out.Format = in.ResponseFormat.JSONSchema.Schema; len(out.Format) == 0 {
			return out, bad("response_format.json_schema.schema gerekli.")
		}
	default:
		return out, bad("Bilinmeyen response_format.")
	}
	room := contextTokens - used
	if room < minReply {
		return out, &failure{http.StatusBadRequest, "context_length_exceeded", fmt.Sprintf("İstek yaklaşık %d jeton; model soru ve cevap için toplam %d jeton okur.", used, contextTokens)}
	}
	if out.MaxTokens = max(in.MaxTokens, in.MaxCompletionTokens); out.MaxTokens <= 0 || out.MaxTokens > room {
		out.MaxTokens = room
	}
	return out, nil
}

// contentOf düz metni ya da parçalı içeriği okur. Görsel yalnızca istekle birlikte gelir; servis adres açmaz.
func contentOf(raw json.RawMessage) (text string, images [][]byte, err error) {
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &text) == nil {
		return text, nil, nil
	}
	var parts []part
	if json.Unmarshal(raw, &parts) != nil {
		return "", nil, bad("content metin ya da parça dizisi olmalı.")
	}
	var b strings.Builder
	for _, p := range parts {
		switch p.Type {
		case "text":
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(p.Text)
		case "image_url":
			head, data, ok := strings.Cut(p.ImageURL.URL, ";base64,")
			if !ok || !strings.HasPrefix(head, "data:image/") {
				return "", nil, bad("Görsel yalnızca data:image/…;base64 biçiminde verilebilir.")
			}
			img, err := base64.StdEncoding.DecodeString(data)
			if err != nil {
				return "", nil, bad("Görsel verisi bozuk.")
			}
			images = append(images, img)
		default:
			return "", nil, bad("Desteklenmeyen içerik türü: " + p.Type)
		}
	}
	return b.String(), images, nil
}

func finishOf(res engine.Result) string {
	switch {
	case len(res.Calls) > 0:
		return "tool_calls"
	case res.Truncated:
		return "length"
	}
	return "stop"
}

func callsOf(res engine.Result, stream bool) (out []toolCall) {
	for i, c := range res.Calls {
		x := toolCall{ID: "call_" + rand.Text(), Type: "function"}
		if stream {
			x.Index = &i
		}
		x.Function.Name, x.Function.Arguments = c.Name, string(c.Arguments)
		out = append(out, x)
	}
	return out
}

func usageOf(res engine.Result) map[string]int {
	return map[string]int{"prompt_tokens": res.PromptTokens, "completion_tokens": res.OutputTokens, "total_tokens": res.PromptTokens + res.OutputTokens}
}

func (s *Service) chat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in chatRequest
	err := readBody(r, &in)
	if err != nil {
		writeError(w, err)
		return
	}
	m, err := s.find(ctx, in.Model)
	if err != nil {
		writeError(w, err)
		return
	}
	req, err := in.translate(m, s.queue.ContextTokens(m.Name))
	if err != nil {
		writeError(w, err)
		return
	}
	end, err := s.begin(ctx, "chat", m.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	id, created := "chatcmpl-"+rand.Text(), time.Now().Unix()
	if in.Stream {
		s.stream(w, r, req, in.StreamOptions.IncludeUsage, id, created, end)
		return
	}
	var text strings.Builder
	res, err := s.run(ctx, req, func(t string) { text.WriteString(t) })
	end(res, err)
	if err != nil {
		writeError(w, err)
		return
	}
	message := map[string]any{"role": "assistant", "content": text.String()}
	if len(res.Calls) > 0 {
		message["tool_calls"] = callsOf(res, false)
		if text.Len() == 0 {
			message["content"] = nil
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "object": "chat.completion", "created": created, "model": req.Model,
		"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finishOf(res)}}, "usage": usageOf(res)})
}

func (s *Service) run(ctx context.Context, req engine.ChatRequest, onText func(string)) (res engine.Result, err error) {
	err = s.queue.Exclusive(ctx, func() error {
		res, err = s.engine.Chat(ctx, req, onText)
		return err
	})
	return res, err
}

// stream parçaları OpenAI biçiminde akıtır. İlk parçadan önceki hata olağan durum koduyla döner;
// model yüklenirken ya da sıra beklenirken bağlantı yorum satırlarıyla açık tutulur.
func (s *Service) stream(w http.ResponseWriter, r *http.Request, req engine.ChatRequest, usage bool, id string, created int64, end func(engine.Result, error)) {
	flush := http.NewResponseController(w)
	started := false
	start := func() {
		if !started {
			started = true
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.WriteHeader(http.StatusOK)
		}
	}
	event := func(v any) {
		start()
		body, _ := json.Marshal(v)
		fmt.Fprintf(w, "data: %s\n\n", body)
		_ = flush.Flush()
	}
	chunk := func(delta map[string]any, finish any) {
		c := map[string]any{"id": id, "object": "chat.completion.chunk", "created": created, "model": req.Model, "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
		if usage {
			c["usage"] = nil
		}
		event(c)
	}
	type outcome struct {
		res engine.Result
		err error
	}
	text, done := make(chan string), make(chan outcome, 1)
	go func() {
		res, err := s.run(r.Context(), req, func(t string) {
			select {
			case text <- t:
			case <-r.Context().Done():
			}
		})
		done <- outcome{res, err}
	}()
	beat := time.NewTicker(s.beat)
	defer beat.Stop()
	first := true
	say := func(delta map[string]any) {
		if first {
			first = false
			delta["role"] = "assistant"
		}
		chunk(delta, nil)
	}
	for {
		select {
		case t := <-text:
			say(map[string]any{"content": t})
		case <-beat.C:
			start()
			fmt.Fprint(w, ": bekle\n\n")
			_ = flush.Flush()
		case o := <-done:
			end(o.res, o.err)
			if o.err != nil {
				if !started {
					writeError(w, o.err)
					return
				}
				_, body := errorBody(o.err)
				event(body)
				return
			}
			if len(o.res.Calls) > 0 {
				say(map[string]any{"tool_calls": callsOf(o.res, true)})
			} else if first {
				say(map[string]any{"content": ""})
			}
			chunk(map[string]any{}, finishOf(o.res))
			if usage {
				event(map[string]any{"id": id, "object": "chat.completion.chunk", "created": created, "model": req.Model, "choices": []any{}, "usage": usageOf(o.res)})
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
			_ = flush.Flush()
			return
		}
	}
}

func (s *Service) embeddings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Model          string
		Input          texts
		EncodingFormat string `json:"encoding_format"`
		Dimensions     int
	}
	err := readBody(r, &in)
	var m engine.Model
	if err == nil {
		m, err = s.find(ctx, in.Model)
	}
	embedder, can := s.engine.(engine.Embedder)
	switch {
	case err != nil:
	case !can || !m.Embedding:
		err = bad("Bu model arama vektörü üretmez.")
	case len(in.Input) == 0 || len(in.Input) > maxInputs:
		err = bad(fmt.Sprintf("input 1 ile %d arasında metin almalı.", maxInputs))
	case in.Dimensions != 0:
		err = bad("dimensions desteklenmiyor.")
	case in.EncodingFormat != "" && in.EncodingFormat != "float" && in.EncodingFormat != "base64":
		err = bad("Bilinmeyen encoding_format.")
	}
	if err != nil {
		writeError(w, err)
		return
	}
	end, err := s.begin(ctx, "embeddings", m.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	var vectors [][]float32
	err = s.queue.Exclusive(ctx, func() error {
		vectors, err = embedder.Embed(ctx, m.Name, in.Input)
		return err
	})
	if err == nil && len(vectors) != len(in.Input) {
		err = fmt.Errorf("motor %d metne %d vektör döndü", len(in.Input), len(vectors))
	}
	var res engine.Result
	for _, t := range in.Input {
		res.PromptTokens += runs.EstimateTokens(t)
	}
	end(res, err)
	if err != nil {
		writeError(w, err)
		return
	}
	data := make([]any, len(vectors))
	for i, v := range vectors {
		var value any = v
		if in.EncodingFormat == "base64" {
			var b bytes.Buffer
			_ = binary.Write(&b, binary.LittleEndian, v) // bellek tamponuna yazmak hata vermez
			value = base64.StdEncoding.EncodeToString(b.Bytes())
		}
		data[i] = map[string]any{"object": "embedding", "index": i, "embedding": value}
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "model": m.Name, "data": data, "usage": map[string]int{"prompt_tokens": res.PromptTokens, "total_tokens": res.PromptTokens}})
}
