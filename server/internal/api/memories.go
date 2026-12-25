package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listMemories(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListMemories(r.Context(), userOf(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	off, err := s.Store.UserSetting(r.Context(), userOf(r).ID, store.SuggestionsOffKey)
	respond(w, err, map[string]any{"memories": list, "suggest": off == ""})
}

// saveMemory yeni hatıra ekler ya da (id doluysa) değiştirir; öneriyi kaydetmek onu onaylar.
func (s *server) saveMemory(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Text string }
	if !readJSON(w, r, &in) || !requireText(w, store.MaxMemory, in.Text) {
		return
	}
	var err error
	if in.ID != "" {
		err = s.Store.UpdateMemory(r.Context(), userOf(r).ID, in.ID, in.Text)
	} else {
		_, err = s.Store.AddMemory(r.Context(), userOf(r).ID, in.Text, false)
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.listMemories(w, r)
}

func (s *server) deleteMemory(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteMemory(r.Context(), userOf(r).ID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listMemories(w, r)
}

func (s *server) setMemorySettings(w http.ResponseWriter, r *http.Request) {
	var in struct{ Suggest bool }
	if !readJSON(w, r, &in) {
		return
	}
	off := "1"
	if in.Suggest {
		off = ""
	}
	if err := s.Store.SetUserSetting(r.Context(), userOf(r).ID, store.SuggestionsOffKey, off); err != nil {
		fail(w, err)
		return
	}
	s.listMemories(w, r)
}
