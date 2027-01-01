package api

import (
	"context"
	"net/url"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type fakeStore struct {
	deleted string
	loaded  []engine.LoadedModel
}

func (f *fakeStore) Pull(ctx context.Context, _ string, _ func(engine.PullProgress)) error {
	<-ctx.Done()
	return ctx.Err()
}
func (f *fakeStore) Delete(_ context.Context, name string) error {
	if name == "yok" {
		return engine.ErrModelNotFound
	}
	f.deleted = name
	return nil
}

func (f *fakeStore) Loaded(context.Context) ([]engine.LoadedModel, error) { return f.loaded, nil }
func (f *fakeStore) Load(_ context.Context, name string, _ int) error {
	f.loaded = append(f.loaded, engine.LoadedModel{Name: name})
	return nil
}
func (f *fakeStore) Unload(_ context.Context, name string) error {
	f.loaded = slices.DeleteFunc(f.loaded, func(m engine.LoadedModel) bool { return m.Name == name })
	return nil
}

func (f *fakeStore) Context(_ context.Context, name string) (engine.ContextInfo, error) {
	switch name {
	case "yok":
		return engine.ContextInfo{}, engine.ErrModelNotFound
	case "küçük":
		return engine.ContextInfo{Max: 2048, TokenBytes: 10}, nil
	case "bilinmiyor":
		return engine.ContextInfo{}, nil
	}
	return engine.ContextInfo{Max: 40960, TokenBytes: 100}, nil
}

func TestContextLengthPerModel(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	m := runs.New(s, echoEngine{}, runs.Options{ContextTokens: 8192, FlushEvery: time.Second})
	t.Cleanup(func() { m.Shutdown(); s.Close() })
	h := New(Options{Web: testWeb(), Store: s, Engine: echoEngine{}, Runs: m, ModelStore: &fakeStore{}})
	sizes := func(model string) (tokens float64, out []float64) {
		got := call(t, h, "GET", "/api/v1/models/context?model="+url.QueryEscape(model), "", 200)
		for _, c := range got["choices"].([]any) {
			out = append(out, c.(map[string]any)["tokens"].(float64))
		}
		return got["tokens"].(float64), out
	}
	if now, all := sizes("m"); now != 8192 || !slices.Equal(all, []float64{4096, 8192, 16384, 32768, 40960}) {
		t.Fatal(now, all)
	}
	if _, all := sizes("küçük"); !slices.Equal(all, []float64{2048}) {
		t.Fatal(all)
	}
	if _, all := sizes("bilinmiyor"); !slices.Equal(all, []float64{4096, 8192}) {
		t.Fatal(all)
	}
	call(t, h, "POST", "/api/v1/models/context", `{"model":"m","tokens":32768}`, 200)
	if now, _ := sizes("m"); now != 32768 || m.ContextTokens("m") != 32768 || m.ContextTokens("öteki") != 8192 {
		t.Fatal(now)
	}
	call(t, h, "POST", "/api/v1/models/context", `{"model":"m","tokens":8192}`, 200)
	if m.ContextTokens("m") != 8192 {
		t.Fatal("varsayılana dönmedi")
	}
	call(t, h, "POST", "/api/v1/models/context", `{"model":"m","tokens":65536}`, 400)
	call(t, h, "POST", "/api/v1/models/context", `{"model":"yok","tokens":4096}`, 502)
	call(t, h, "GET", "/api/v1/models/context", "", 400)
}

func TestLoadAndReleaseGPU(t *testing.T) {
	f := &fakeStore{}
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	block := &blockingEngine{started: make(chan struct{})}
	m := runs.New(s, block, runs.Options{ContextTokens: 8192, FlushEvery: time.Second})
	t.Cleanup(func() { m.Shutdown(); s.Close() })
	h := New(Options{Web: testWeb(), Store: s, Engine: block, Runs: m, ModelStore: f})

	call(t, h, "POST", "/api/v1/models/load", `{"model":"m"}`, 200)
	if n := len(call(t, h, "GET", "/api/v1/system/resources", "", 200)["loaded"].([]any)); n != 1 {
		t.Fatalf("yüklü model sayısı %d", n)
	}
	call(t, h, "POST", "/api/v1/system/release-gpu", `{}`, 200)
	if len(f.loaded) != 0 {
		t.Fatal("model bellekte kaldı")
	}
	chat, _ := s.CreateChat(context.Background(), store.LocalUserID, "m")
	if _, err := m.Send(context.Background(), store.LocalUserID, chat.ID, "a", "m"); err != nil {
		t.Fatal(err)
	}
	<-block.started
	if c := errorCode(call(t, h, "POST", "/api/v1/system/release-gpu", `{}`, 409)); c != "gpu_busy" {
		t.Fatalf("%v", c)
	}
}

type blockingEngine struct {
	echoEngine
	started chan struct{}
	release chan struct{} // nil: yalnızca iptalle biter
}

func (b *blockingEngine) Chat(ctx context.Context, _ engine.ChatRequest, _ func(string)) (engine.Result, error) {
	close(b.started)
	select {
	case <-b.release:
		return engine.Result{}, nil
	case <-ctx.Done():
		return engine.Result{}, ctx.Err()
	}
}

func TestModelLibraryEndpoints(t *testing.T) {
	f := &fakeStore{}
	d := library.New(f, func() (int64, error) { return 1 << 40, nil })
	t.Cleanup(d.Shutdown)
	h := New(Options{Web: testWeb(), ModelStore: f, Downloads: d})

	if c := errorCode(call(t, h, "POST", "/api/v1/models", `{"name":"hf.co/a/b"}`, 400)); c != "bad_model_name" {
		t.Errorf("%v", c)
	}
	list := call(t, h, "POST", "/api/v1/models", `{"name":"m:1"}`, 200)["downloads"].([]any)
	if list[0].(map[string]any)["status"] != "running" {
		t.Fatalf("%v", list)
	}
	if c := errorCode(call(t, h, "POST", "/api/v1/models", `{"name":"n"}`, 409)); c != "download_busy" {
		t.Errorf("%v", c)
	}
	call(t, h, "POST", "/api/v1/downloads/cancel", `{"name":"m:1"}`, 200)

	call(t, h, "DELETE", "/api/v1/models?name=qwen2.5:7b", `{}`, 200)
	if f.deleted != "qwen2.5:7b" {
		t.Errorf("silinen: %q", f.deleted)
	}
	call(t, h, "DELETE", "/api/v1/models?name=yok", `{}`, 404)
	if w := do(h, "DELETE", "/api/v1/models?name=x", "", nil); w.Code != 415 {
		t.Errorf("JSON olmayan silme isteği: %d", w.Code)
	}
}
