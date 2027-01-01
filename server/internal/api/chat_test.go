package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/apps"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/artifacts"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/bridge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/connections"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/paint"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/sandbox"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/schedule"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/speech"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/study"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/update"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/voice"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/workspace"
)

type echoEngine struct{ err error }

func (e echoEngine) Name() string { return "test" }
func (e echoEngine) Version(context.Context) (string, error) {
	if e.err != nil {
		return "", e.err
	}
	return "9.9.9", nil
}
func (e echoEngine) Models(context.Context) ([]engine.Model, error) {
	return []engine.Model{{Name: "m"}}, e.err
}
func (e echoEngine) Chat(_ context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	if e.err != nil {
		return engine.Result{}, e.err
	}
	on("yankı: ")
	on(r.Messages[len(r.Messages)-1].Content)
	return engine.Result{}, nil
}

func chatServer(t *testing.T, e engine.Engine) http.Handler {
	t.Helper()
	return chatServerWith(t, e, 0)
}

func chatServerWith(t *testing.T, e engine.Engine, notifyAfter time.Duration) http.Handler {
	t.Helper()
	h, _ := chatServerIn(t, e, notifyAfter)
	return h
}

// chatServerIn veri klasörünü de döner.
func chatServerIn(t *testing.T, e engine.Engine, notifyAfter time.Duration) (http.Handler, string) {
	t.Helper()
	o, dir := fullOptions(t, e, notifyAfter)
	return New(o), dir
}

func fullOptions(t *testing.T, e engine.Engine, notifyAfter time.Duration) (Options, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	installer := helpers.New(filepath.Join(dir, "helpers"), slices.Concat(speech.Catalog, voice.Catalog, paint.Catalog, sandbox.Catalog))
	python := sandbox.New(s, installer)
	closed := workspace.NewWSL(filepath.Join(dir, "linux"), false, installer)
	projects := workspace.New(s, filepath.Join(dir, "workspaces"), closed)
	computer := bridge.New(s, "t")
	box := tools.NewBox(s, slices.Concat(runs.Builtins(s, nil, nil), []tools.Tool{python.Tool()}, projects.Tools(), computer.Tools())...)
	m := runs.New(s, e, runs.Options{ContextTokens: 8192, FlushEvery: time.Second, NotifyAfter: notifyAfter, Tools: box})
	background := jobs.NewManager(s, m, e, jobs.Options{Tools: box, Web: websearch.New(s)})
	p := paint.New(s, installer, m.Exclusive, func(context.Context) error { return nil })
	t.Cleanup(func() { background.Shutdown(); p.Shutdown(); m.Shutdown(); s.Close() })
	index := knowledge.New(s, e, m.Exclusive)
	return Options{Version: "t", Print: func(_ context.Context, page []byte) ([]byte, error) { return append([]byte("%PDF "), page...), nil }, Web: testWeb(), Store: s, Access: access.New(s), Engine: e, Runs: m, Knowledge: index, Apps: apps.New(s, e, m, index), Search: websearch.New(s), Artifacts: artifacts.New(s, e, m.Exclusive, m.ContextTokens), Studies: study.New(s, e, m.Exclusive, m.ContextTokens),
		Helpers: installer, HelperDownloads: library.New(installer, func() (int64, error) { return 1 << 40, nil }), Speech: speech.New(s, installer, filepath.Join(dir, "speech")), Voice: voice.New(s, installer), Paint: p, Tools: box, Bridge: computer, Updates: update.NewUpdater(update.NewDir(dir), "6.0.0", "http://127.0.0.1:1", "", nil, nil), Sandbox: python, Jobs: background, Workspaces: projects, WorkspaceEnv: closed, Schedules: schedule.New(s, background), Connections: connections.New(s, filepath.Join(dir, "connections"))}, dir
}

func call(t *testing.T, h http.Handler, method, path, body string, wantCode int) map[string]any {
	t.Helper()
	w := do(h, method, path, body, nil)
	if w.Code != wantCode {
		t.Fatalf("%s %s: kod=%d %s", method, path, w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func errorCode(m map[string]any) any { return m["error"].(map[string]any)["code"] }

func TestChatFlow(t *testing.T) {
	h := chatServer(t, echoEngine{})
	chat := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)
	base := "/api/v1/chats/" + chat["id"].(string)
	turn := call(t, h, "POST", base+"/messages", `{"content":"selam","model":"m"}`, 202)
	runID := turn["runId"].(string)

	w := do(h, "GET", "/api/v1/runs/"+runID+"/stream", "", nil)
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("tür: %s", ct)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "event: snapshot\n") || !strings.Contains(body, "event: done\ndata: {\"status\":\"complete\"") {
		t.Fatalf("akış: %s", body)
	}

	got := call(t, h, "GET", base, "", 200)
	msgs := got["messages"].([]any)
	last := msgs[1].(map[string]any)
	if len(msgs) != 2 || last["content"] != "yankı: selam" {
		t.Fatalf("mesajlar: %v", msgs)
	}
	call(t, h, "POST", base+"/messages/"+last["id"].(string)+"/regenerate", `{"model":"m"}`, 202)
	if n := len(call(t, h, "GET", "/api/v1/chats", "", 200)["chats"].([]any)); n != 1 {
		t.Fatalf("sohbet sayısı %d", n)
	}
}

func TestChatInputErrors(t *testing.T) {
	h := chatServer(t, echoEngine{})
	id := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	cases := []struct {
		path, body string
		status     int
		code       string
	}{
		{"/api/v1/chats", `{}`, 400, "model_required"},
		{"/api/v1/chats", `{bozuk`, 400, "invalid_json"},
		{"/api/v1/chats/" + id + "/messages", `{"content":" ","model":"m"}`, 400, "empty_message"},
		{"/api/v1/chats/" + id + "/messages", `{"content":"` + strings.Repeat("a", 60000) + `","model":"m"}`, 400, "message_too_long"},
		{"/api/v1/chats/yok/messages", `{"content":"a","model":"m"}`, 404, "not_found"},
		{"/api/v1/runs/yok/cancel", `{}`, 404, "not_found"},
	}
	for _, c := range cases {
		if got := errorCode(call(t, h, "POST", c.path, c.body, c.status)); got != c.code {
			t.Errorf("%s: %v, beklenen %s", c.path, got, c.code)
		}
	}
}

func TestEngineDownIsReported(t *testing.T) {
	h := chatServer(t, echoEngine{err: engine.ErrUnavailable})
	eng := call(t, h, "GET", "/api/v1/health", "", 200)["engine"].(map[string]any)
	if eng["ok"] != false || eng["errorCode"] != "engine_unavailable" {
		t.Fatalf("%v", eng)
	}
	if code := errorCode(call(t, h, "GET", "/api/v1/models", "", 503)); code != "engine_unavailable" {
		t.Fatalf("%v", code)
	}
}

func TestToolEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	list := call(t, h, "POST", "/api/v1/tools", `{"name":"calculate","enabled":false}`, 200)["tools"].([]any)
	off := 0
	for _, x := range list {
		if x.(map[string]any)["enabled"] == false {
			off++
		}
	}
	if len(list) != 19 || off != 1 {
		t.Fatal(list)
	}
	call(t, h, "POST", "/api/v1/tools", `{"name":"yok"}`, 404)
	if got := call(t, h, "GET", "/api/v1/tool-calls", "", 200)["calls"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
	call(t, h, "POST", "/api/v1/runs/yok/calls/x", `{"decision":"once"}`, 404)
}
