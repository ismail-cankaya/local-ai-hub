package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listJobs(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Jobs(r.Context(), store.LocalUserID)
	respond(w, err, map[string]any{"jobs": list})
}

func (s *server) createJob(w http.ResponseWriter, r *http.Request) {
	var in jobs.New
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	job, err := s.Jobs.Create(r.Context(), store.LocalUserID, in)
	respond(w, err, map[string]any{"job": job})
}

func (s *server) decideJob(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string
		Steps  []string
	}
	if !readJSON(w, r, &in) {
		return
	}
	job, err := s.Jobs.Decide(r.Context(), store.LocalUserID, r.PathValue("id"), in.Action, in.Steps)
	respond(w, err, map[string]any{"job": job})
}
