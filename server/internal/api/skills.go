package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listSkills(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Skills(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"skills": list})
}

func (s *server) saveSkill(w http.ResponseWriter, r *http.Request) {
	var in store.Skill
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) || !requireText(w, 200, in.Description) || !requireText(w, maxInstructions, in.Steps) {
		return
	}
	if err := s.Store.SaveSkill(r.Context(), userOf(r).ID, in); err != nil {
		fail(w, err)
		return
	}
	s.listSkills(w, r)
}

func (s *server) deleteSkill(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteSkill(r.Context(), userOf(r).ID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listSkills(w, r)
}
