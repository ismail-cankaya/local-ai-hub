package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listSchedules(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Schedules(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"schedules": list})
}

func (s *server) addSchedule(w http.ResponseWriter, r *http.Request) {
	var in store.Schedule
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) || !s.allowFolder(w, r, in.Folder) {
		return
	}
	in.UserID = userOf(r).ID
	x, err := s.Schedules.Add(r.Context(), in)
	respond(w, err, map[string]any{"schedule": x})
}

func (s *server) editSchedule(w http.ResponseWriter, r *http.Request) {
	var in store.Schedule
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) || !s.allowFolder(w, r, in.Folder) {
		return
	}
	in.ID, in.UserID = r.PathValue("id"), userOf(r).ID
	x, err := s.Schedules.Edit(r.Context(), in)
	respond(w, err, map[string]any{"schedule": x})
}

func (s *server) enableSchedule(w http.ResponseWriter, r *http.Request) {
	var in struct{ Enabled bool }
	if !readJSON(w, r, &in) {
		return
	}
	respond(w, s.Schedules.Enable(r.Context(), userOf(r).ID, r.PathValue("id"), in.Enabled), done)
}

func (s *server) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteSchedule(r.Context(), userOf(r).ID, r.PathValue("id")), done)
}
