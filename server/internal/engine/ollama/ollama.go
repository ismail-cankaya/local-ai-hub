// Package ollama engine arayüzünü yerel Ollama API'siyle uygular.
package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

// En düşük sürüm: daha eskilerin model indirme ucunda güvenlik açığı var (ADR-0003).
var minVersion = [3]int{0, 35, 0}

type Client struct {
	base string
	http *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		// Toplam süre sınırı yok: uzun cevap ve model yükleme dakikalar sürebilir.
		http: &http.Client{Transport: &http.Transport{
			Proxy:       nil,
			DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
		}},
	}
}

func (c *Client) Name() string { return "ollama" }

func (c *Client) Version(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out struct{ Version string }
	if err := c.getJSON(ctx, "/api/version", &out); err != nil {
		return "", err
	}
	if !supported(out.Version) {
		return out.Version, engine.ErrOutdated
	}
	return out.Version, nil
}

func (c *Client) Models(ctx context.Context) ([]engine.Model, error) {
	if _, err := c.Version(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var out struct {
		Models []struct {
			Name         string
			Size         int64
			RemoteHost   string `json:"remote_host"`
			Capabilities []string
			Details      struct {
				ParameterSize     string `json:"parameter_size"`
				QuantizationLevel string `json:"quantization_level"`
			}
		}
	}
	if err := c.getJSON(ctx, "/api/tags", &out); err != nil {
		return nil, err
	}
	models := []engine.Model{}
	for _, m := range out.Models {
		if m.RemoteHost != "" || strings.HasSuffix(m.Name, "cloud") {
			continue // bulutta çalışır, veri bilgisayardan çıkar
		}
		models = append(models, engine.Model{Name: m.Name, SizeBytes: m.Size,
			Parameters: m.Details.ParameterSize, Quantization: m.Details.QuantizationLevel,
			Vision:    slices.Contains(m.Capabilities, "vision"),
			Tools:     slices.Contains(m.Capabilities, "tools"),
			Embedding: slices.Contains(m.Capabilities, "embedding") && !slices.Contains(m.Capabilities, "completion")})
	}
	return models, nil
}

func (c *Client) Chat(ctx context.Context, req engine.ChatRequest, onText func(string)) (engine.Result, error) {
	var res engine.Result
	if _, err := c.Version(ctx); err != nil {
		return res, err
	}
	type call struct {
		Function struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"function"`
	}
	type message struct {
		Role     string   `json:"role"`
		Content  string   `json:"content"`
		Images   [][]byte `json:"images,omitempty"` // JSON'da base64
		Calls    []call   `json:"tool_calls,omitempty"`
		ToolName string   `json:"tool_name,omitempty"`
	}
	messages := make([]message, len(req.Messages))
	for i, m := range req.Messages {
		messages[i] = message{Role: m.Role, Content: m.Content, Images: m.Images, ToolName: m.Tool}
		for _, c := range m.Calls {
			var x call
			x.Function.Name, x.Function.Arguments = c.Name, c.Arguments
			messages[i].Calls = append(messages[i].Calls, x)
		}
	}
	options := map[string]any{"num_ctx": req.ContextTokens, "num_predict": req.MaxTokens}
	if req.Temperature != nil {
		options["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		options["top_p"] = *req.TopP
	}
	if req.Seed != nil {
		options["seed"] = *req.Seed
	}
	if len(req.Stop) > 0 {
		options["stop"] = req.Stop
	}
	body := map[string]any{"model": req.Model, "messages": messages, "stream": true, "options": options}
	if req.Format != nil {
		body["format"] = req.Format
	}
	if len(req.Tools) > 0 {
		list := make([]map[string]any, len(req.Tools))
		for i, t := range req.Tools {
			list[i] = map[string]any{"type": "function", "function": t}
		}
		body["tools"] = list
	}
	resp, err := c.send(ctx, http.MethodPost, "/api/chat", body)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	lines := bufio.NewReader(resp.Body)
	for {
		line, readErr := lines.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var part struct {
				Message         message
				Error           string
				Done            bool
				DoneReason      string `json:"done_reason"`
				PromptEvalCount int    `json:"prompt_eval_count"`
				EvalCount       int    `json:"eval_count"`
				EvalDuration    int64  `json:"eval_duration"`
			}
			if err := json.Unmarshal(line, &part); err != nil {
				return res, fmt.Errorf("Ollama cevabı okunamadı: %w", err)
			}
			if part.Error != "" {
				return res, fmt.Errorf("Ollama: %s", part.Error)
			}
			if part.Message.Content != "" {
				onText(part.Message.Content)
			}
			for _, x := range part.Message.Calls {
				args := x.Function.Arguments
				if len(args) == 0 || args[0] != '{' {
					args = json.RawMessage("{}")
				}
				res.Calls = append(res.Calls, engine.ToolCall{Name: x.Function.Name, Arguments: args})
			}
			if part.Done {
				return engine.Result{Calls: res.Calls, PromptTokens: part.PromptEvalCount, OutputTokens: part.EvalCount,
					Generation: time.Duration(part.EvalDuration), Truncated: part.DoneReason == "length"}, nil
			}
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			return res, fmt.Errorf("Ollama akışı yarıda kesildi: %w", readErr)
		}
	}
}

func (c *Client) Embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	resp, err := c.send(ctx, http.MethodPost, "/api/embed", map[string]any{"model": model, "input": texts})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct{ Embeddings [][]float32 }
	return out.Embeddings, json.NewDecoder(resp.Body).Decode(&out)
}

func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return wrapDial(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func wrapDial(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %v", engine.ErrUnavailable, err)
}

func statusError(resp *http.Response) error {
	var out struct{ Error string }
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s", engine.ErrModelNotFound, out.Error)
	}
	return fmt.Errorf("Ollama %d: %s", resp.StatusCode, out.Error)
}

func supported(version string) bool {
	core, _, _ := strings.Cut(version, "-")
	parts := strings.Split(core, ".")
	for i, min := range minVersion {
		n := 0
		if i < len(parts) {
			n, _ = strconv.Atoi(parts[i])
		}
		if n != min {
			return n > min
		}
	}
	return true
}
