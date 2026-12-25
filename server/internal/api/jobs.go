package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
)

func (s *server) listJobs(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Jobs(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"jobs": list})
}

func (s *server) createJob(w http.ResponseWriter, r *http.Request) {
	var in jobs.New
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	job, err := s.Jobs.Create(r.Context(), userOf(r).ID, in)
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
	job, err := s.Jobs.Decide(r.Context(), userOf(r).ID, r.PathValue("id"), in.Action, in.Steps)
	respond(w, err, map[string]any{"job": job})
}
