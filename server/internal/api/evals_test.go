package api

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/evals"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestCompareEndpoint(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	m := runs.New(s, echoEngine{}, runs.Options{ContextTokens: 8192, FlushEvery: time.Second})
	e := evals.New(echoEngine{}, m, s)
	t.Cleanup(func() { e.Shutdown(); m.Shutdown(); s.Close() })
	h := New(Options{Web: testWeb(), Store: s, Runs: m, Evals: e})

	if c := errorCode(call(t, h, "POST", "/api/v1/evals", `{"prompt":"x","models":["a"]}`, 400)); c != "eval_input" {
		t.Errorf("%v", c)
	}
	call(t, h, "POST", "/api/v1/evals", `{"prompt":"selam","models":["a","b"]}`, 200)
	for range 200 {
		job := call(t, h, "GET", "/api/v1/evals", "", 200)["job"].(map[string]any)
		if job["running"] == false {
			if got := job["answers"].([]any)[1].(map[string]any)["text"]; got != "yankı: selam" {
				t.Fatalf("%v", got)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("bitmedi")
}
