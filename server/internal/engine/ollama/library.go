package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

func (c *Client) Pull(ctx context.Context, name string, onProgress func(engine.PullProgress)) error {
	if _, err := c.Version(ctx); err != nil {
		return err
	}
	resp, err := c.send(ctx, http.MethodPost, "/api/pull", map[string]any{"model": name, "stream": true})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var p struct {
			Status, Digest, Error string
			Total, Completed      int64
		}
		if err := json.Unmarshal(lines.Bytes(), &p); err != nil {
			return fmt.Errorf("Ollama cevabı okunamadı: %w", err)
		}
		switch {
		case strings.Contains(p.Error, "does not exist") || strings.Contains(p.Error, "not found"):
			return fmt.Errorf("%w: %s", engine.ErrModelNotFound, p.Error)
		case p.Error != "":
			return fmt.Errorf("Ollama: %s", p.Error)
		case p.Status == "success":
			return nil
		case p.Digest != "" && p.Total > 0:
			onProgress(engine.PullProgress{Digest: p.Digest, Total: p.Total, Completed: p.Completed})
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(errors.New("indirme yarıda kesildi"), lines.Err())
}

func (c *Client) Delete(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := c.send(ctx, http.MethodDelete, "/api/delete", map[string]any{"model": name})
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *Client) Loaded(ctx context.Context) ([]engine.LoadedModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out struct {
		Models []struct {
			Name     string
			Size     int64
			SizeVRAM int64 `json:"size_vram"`
		}
	}
	if err := c.getJSON(ctx, "/api/ps", &out); err != nil {
		return nil, err
	}
	loaded := []engine.LoadedModel{}
	for _, m := range out.Models {
		loaded = append(loaded, engine.LoadedModel{Name: m.Name, Size: m.Size, OnGPU: m.SizeVRAM})
	}
	return loaded, nil
}

// Load modeli sohbetle aynı bağlam boyutunda belleğe alır; boyut farklı olsa motor yeniden yüklerdi.
func (c *Client) Load(ctx context.Context, name string, contextTokens int) error {
	return c.generate(ctx, map[string]any{"model": name, "stream": false, "options": map[string]int{"num_ctx": contextTokens}})
}

func (c *Client) Unload(ctx context.Context, name string) error {
	return c.generate(ctx, map[string]any{"model": name, "stream": false, "keep_alive": 0})
}

func (c *Client) generate(ctx context.Context, in map[string]any) error {
	resp, err := c.send(ctx, http.MethodPost, "/api/generate", in)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// send JSON gövdeli istek yapar; 200 dışındaki cevabı hataya çevirir.
func (c *Client) send(ctx context.Context, method, path string, in any) (*http.Response, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(r)
	if err != nil {
		return nil, wrapDial(ctx, err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, statusError(resp)
	}
	return resp, nil
}

// Context modelin dosyasındaki bilgiden bağlam sınırını ve jeton başına belleği çıkarır.
func (c *Client) Context(ctx context.Context, name string) (out engine.ContextInfo, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := c.send(ctx, http.MethodPost, "/api/show", map[string]any{"model": name})
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	var show struct {
		Info map[string]any `json:"model_info"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&show); err != nil {
		return out, err
	}
	arch, _ := show.Info["general.architecture"].(string)
	num := func(key string) float64 { v, _ := show.Info[arch+"."+key].(float64); return v }
	out.Max = int(num("context_length"))
	layers, heads := num("block_count"), num("attention.head_count")
	if layers == 0 || heads == 0 {
		return out, nil
	}
	shared := num("attention.head_count_kv") // katmanların hepsindeki toplamı
	if shared == 0 {
		shared = heads
	}
	shared *= layers
	if each, ok := show.Info[arch+".attention.head_count_kv"].([]any); ok {
		shared = 0
		for _, v := range each {
			n, _ := v.(float64)
			shared += n
		}
	}
	key, value := num("attention.key_length"), num("attention.value_length")
	if key == 0 {
		key = num("embedding_length") / heads
	}
	if value == 0 {
		value = key
	}
	out.TokenBytes = int64(shared * (key + value) * 2) // 16 bitlik sayılar
	return out, nil
}
