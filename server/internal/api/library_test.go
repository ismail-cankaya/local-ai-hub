package api

import (
	"context"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
)

type fakeStore struct{ deleted string }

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
