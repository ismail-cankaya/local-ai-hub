package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/connections"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listConnections(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Connections(r.Context(), store.LocalUserID)
	s.replyConnections(w, list, err)
}

func (s *server) replyConnections(w http.ResponseWriter, list []store.Connection, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": list})
}

func (s *server) saveConnection(w http.ResponseWriter, r *http.Request) {
	var in connections.Input
	if !readJSON(w, r, &in) {
		return
	}
	if _, err := s.Connections.Save(r.Context(), store.LocalUserID, in); err != nil {
		fail(w, err)
		return
	}
	s.listConnections(w, r)
}

func (s *server) refreshConnection(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Connections.Refresh(r.Context(), store.LocalUserID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listConnections(w, r)
}

func (s *server) enableConnection(w http.ResponseWriter, r *http.Request) {
	var in struct{ Enabled bool }
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Connections.SetEnabled(r.Context(), store.LocalUserID, r.PathValue("id"), in.Enabled); err != nil {
		fail(w, err)
		return
	}
	s.listConnections(w, r)
}

// approveTool aracı gördüğü tanımıyla açar; boş fingerprint kapatır.
func (s *server) approveTool(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Fingerprint string }
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Store.ApproveTool(r.Context(), store.LocalUserID, r.PathValue("id"), in.Name, in.Fingerprint); err != nil {
		fail(w, err)
		return
	}
	s.listConnections(w, r)
}

func (s *server) deleteConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.Connections.Delete(r.Context(), store.LocalUserID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listConnections(w, r)
}
