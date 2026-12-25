package api

import (
	"net/http"
	"strconv"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listTools(w http.ResponseWriter, r *http.Request) {
	list, err := s.Tools.List(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	scores, err := s.Store.LatestEvalRuns(r.Context(), store.LocalUserID, "tools")
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": list, "scores": scores})
}

func (s *server) setTool(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    string
		Enabled bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Tools.SetEnabled(r.Context(), in.Name, in.Enabled); err != nil {
		fail(w, err)
		return
	}
	s.listTools(w, r)
}

func (s *server) toolCalls(w http.ResponseWriter, r *http.Request) {
	const page = 50
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	calls, err := s.Store.ToolCalls(r.Context(), store.LocalUserID, before, page+1)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"calls": calls[:min(len(calls), page)], "more": len(calls) > page})
}

// decideCall onay bekleyen araç çağrısına kullanıcının kararını verir.
func (s *server) decideCall(w http.ResponseWriter, r *http.Request) {
	var in struct{ Decision string }
	if !readJSON(w, r, &in) {
		return
	}
	run, err := s.Store.GetRun(r.Context(), store.LocalUserID, r.PathValue("id"))
	if err == nil {
		err = s.Runs.Decide(run.ID, r.PathValue("call"), in.Decision)
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
