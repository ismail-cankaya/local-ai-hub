package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/workspace"
)

func (s *server) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Workspaces(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"workspaces": list, "env": s.WorkspaceEnv.State()})
}

func (s *server) createWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct{ Folder, Title, Model, Setup, Test string }
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	x, err := s.Workspaces.Create(r.Context(), store.Workspace{UserID: userOf(r).ID, Folder: in.Folder, Title: in.Title, Setup: in.Setup, Test: in.Test}, in.Model)
	respond(w, err, map[string]any{"workspace": x})
}

func (s *server) getWorkspace(w http.ResponseWriter, r *http.Request) {
	x, err := s.Workspaces.State(r.Context(), userOf(r).ID, r.PathValue("id"))
	respond(w, err, map[string]any{"workspace": x, "env": s.WorkspaceEnv.State()})
}

func (s *server) setWorkspaceCommands(w http.ResponseWriter, r *http.Request) {
	var in struct{ Setup, Test string }
	if !readJSON(w, r, &in) {
		return
	}
	respond(w, s.Workspaces.SetCommands(r.Context(), userOf(r).ID, r.PathValue("id"), in.Setup, in.Test), done)
}

func (s *server) applyWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct{ Files []workspace.Pick }
	if !readJSON(w, r, &in) {
		return
	}
	respond(w, s.Workspaces.Apply(r.Context(), userOf(r).ID, r.PathValue("id"), in.Files), done)
}

func (s *server) discardWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct{ Paths []string }
	if !readJSON(w, r, &in) {
		return
	}
	respond(w, s.Workspaces.Discard(r.Context(), userOf(r).ID, r.PathValue("id"), in.Paths), done)
}

func (s *server) refreshWorkspace(w http.ResponseWriter, r *http.Request) {
	out, err := s.Workspaces.Refresh(r.Context(), userOf(r).ID, r.PathValue("id"))
	respond(w, err, out)
}

func (s *server) prepareWorkspace(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Workspaces.Prepare(r.Context(), userOf(r).ID, r.PathValue("id")), done)
}

func (s *server) installWorkspaceEnv(w http.ResponseWriter, r *http.Request) {
	var in struct{ Languages []string }
	if !readJSON(w, r, &in) {
		return
	}
	err := s.WorkspaceEnv.Install(in.Languages)
	respond(w, err, map[string]any{"env": s.WorkspaceEnv.State()})
}
