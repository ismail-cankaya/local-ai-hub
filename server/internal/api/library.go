package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
)

func (s *server) listDownloads(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"downloads": s.Downloads.List()})
}

func (s *server) startDownload(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	switch err := s.Downloads.Start(in.Name); {
	case errors.Is(err, library.ErrBadName):
		writeError(w, http.StatusBadRequest, "bad_model_name")
	case errors.Is(err, library.ErrBusy):
		writeError(w, http.StatusConflict, "download_busy")
	default:
		s.listDownloads(w, r)
	}
}

func (s *server) cancelDownload(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	s.Downloads.Cancel(in.Name)
	s.listDownloads(w, r)
}

func (s *server) deleteModel(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !requireModel(w, name) {
		return
	}
	if err := s.ModelStore.Delete(r.Context(), name); err != nil {
		code := runs.ErrorCode(err)
		status := http.StatusBadGateway
		if code == "model_not_found" {
			status = http.StatusNotFound
		}
		writeError(w, status, code)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// contextSizes seçilebilen bağlam uzunluklarıdır; modelin kendi sınırı da eklenir.
var contextSizes = []int{4096, 8192, 16384, 32768, 65536, 131072}

type contextChoice struct {
	Tokens int   `json:"tokens"`
	Extra  int64 `json:"extra"` // varsayılana göre fazladan bellek; bilinmiyorsa 0
}

func (s *server) contextChoices(r *http.Request, model string) ([]contextChoice, error) {
	info, err := s.ModelStore.Context(r.Context(), model)
	if err != nil {
		return nil, err
	}
	usual := s.Runs.DefaultContext()
	most := cmp.Or(info.Max, usual) // sınırı bilinmeyen model büyütülmez
	out := []contextChoice{}
	for _, n := range contextSizes {
		if n <= most {
			out = append(out, contextChoice{n, int64(n-usual) * info.TokenBytes})
		}
	}
	if most < contextSizes[len(contextSizes)-1] && !slices.Contains(contextSizes, most) {
		out = append(out, contextChoice{most, int64(most-usual) * info.TokenBytes})
	}
	return out, nil
}

func (s *server) getContext(w http.ResponseWriter, r *http.Request) {
	model := r.URL.Query().Get("model")
	if !requireModel(w, model) {
		return
	}
	choices, err := s.contextChoices(r, model)
	if err != nil {
		writeError(w, http.StatusBadGateway, runs.ErrorCode(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": s.Runs.ContextTokens(model), "usual": s.Runs.DefaultContext(), "choices": choices})
}

// setContext modelin bağlam uzunluğunu değiştirir; model bellekteyse sonraki soruda yeniden yüklenir.
func (s *server) setContext(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Model  string
		Tokens int
	}
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	choices, err := s.contextChoices(r, in.Model)
	if err != nil {
		writeError(w, http.StatusBadGateway, runs.ErrorCode(err))
		return
	}
	if !slices.ContainsFunc(choices, func(c contextChoice) bool { return c.Tokens == in.Tokens }) {
		writeError(w, http.StatusBadRequest, "bad_context")
		return
	}
	if in.Tokens == s.Runs.DefaultContext() {
		in.Tokens = 0
	}
	respond(w, s.Store.SetContextTokens(r.Context(), in.Model, in.Tokens), done)
}
