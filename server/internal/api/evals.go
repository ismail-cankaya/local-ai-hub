package api

import (
	"errors"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/evals"
)

func (s *server) getEvals(w http.ResponseWriter, r *http.Request) {
	scores, err := s.Evals.Scores(r.Context(), "exam")
	toolScores, toolErr := s.Evals.Scores(r.Context(), "tools")
	if err = errors.Join(err, toolErr); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": s.Evals.Current(), "scores": scores, "toolScores": toolScores})
}

func (s *server) startEval(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Models []string
		Prompt string // doluysa yan yana deneme, boşsa sınama
		Tools  bool   // Türkçe sınama yerine araç sınaması
	}
	if !readJSON(w, r, &in) {
		return
	}
	var err error
	switch {
	case in.Prompt != "":
		err = s.Evals.StartCompare(in.Prompt, in.Models)
	case in.Tools:
		err = s.Evals.StartTools(in.Models)
	default:
		err = s.Evals.StartExam(in.Models)
	}
	switch {
	case errors.Is(err, evals.ErrBusy):
		writeError(w, http.StatusConflict, "eval_busy")
	case errors.Is(err, evals.ErrInput):
		writeError(w, http.StatusBadRequest, "eval_input")
	default:
		s.getEvals(w, r)
	}
}

func (s *server) cancelEval(w http.ResponseWriter, r *http.Request) {
	s.Evals.Cancel()
	s.getEvals(w, r)
}
