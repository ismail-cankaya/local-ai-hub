package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// maxInstructions iki talimat birlikte bağlamın yarısını geçmesin diye seçildi.
const maxInstructions = 4000

// requireText zorunlu bir metnin dolu ve sınırın altında olduğunu denetler.
func requireText(w http.ResponseWriter, limit int, text string) bool {
	if strings.TrimSpace(text) == "" {
		writeError(w, http.StatusBadRequest, "text_required")
		return false
	}
	return within(w, limit, text)
}

func within(w http.ResponseWriter, limit int, text string) bool {
	if utf8.RuneCountInString(text) > limit {
		writeError(w, http.StatusBadRequest, "text_too_long")
		return false
	}
	return true
}

func (s *server) listAssistants(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAssistants(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"assistants": list})
}

func (s *server) saveAssistant(w http.ResponseWriter, r *http.Request) {
	var in store.Assistant
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) || !requireText(w, maxInstructions, in.Instructions) {
		return
	}
	if _, err := s.Store.SaveAssistant(r.Context(), userOf(r).ID, in); err != nil {
		fail(w, err)
		return
	}
	s.listAssistants(w, r)
}

func (s *server) deleteAssistant(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteAssistant(r.Context(), userOf(r).ID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listAssistants(w, r)
}

func (s *server) getInstructions(w http.ResponseWriter, r *http.Request) {
	text, err := s.Store.UserSetting(r.Context(), userOf(r).ID, store.InstructionsKey)
	respond(w, err, map[string]any{"text": text})
}

func (s *server) setInstructions(w http.ResponseWriter, r *http.Request) {
	var in struct{ Text string }
	if !readJSON(w, r, &in) || !within(w, maxInstructions, in.Text) {
		return
	}
	if err := s.Store.SetUserSetting(r.Context(), userOf(r).ID, store.InstructionsKey, strings.TrimSpace(in.Text)); err != nil {
		fail(w, err)
		return
	}
	s.getInstructions(w, r)
}

func (s *server) listPrompts(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListPrompts(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"prompts": list})
}

func (s *server) savePrompt(w http.ResponseWriter, r *http.Request) {
	var in store.Prompt
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Title) || !requireText(w, maxInstructions, in.Content) {
		return
	}
	if _, err := s.Store.SavePrompt(r.Context(), userOf(r).ID, in); err != nil {
		fail(w, err)
		return
	}
	s.listPrompts(w, r)
}

func (s *server) deletePrompt(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeletePrompt(r.Context(), userOf(r).ID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listPrompts(w, r)
}
