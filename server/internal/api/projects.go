package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// maxProjectInstructions genel ve asistan talimatıyla birlikte bağlama sığsın diye daha kısadır.
const maxProjectInstructions = 2000

func (s *server) listProjects(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListProjects(r.Context(), store.LocalUserID)
	respond(w, err, map[string]any{"projects": list})
}

func (s *server) saveProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		store.Project
		Folder string
	}
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) || !within(w, maxProjectInstructions, in.Instructions) || !s.allowFolder(w, r, in.Folder) {
		return
	}
	p, err := s.Store.SaveProject(r.Context(), store.LocalUserID, in.Project, in.Folder)
	if err == nil && in.Folder != "" {
		s.Knowledge.Wake()
	}
	respond(w, err, map[string]any{"project": p})
}

func (s *server) deleteProject(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteProject(r.Context(), store.LocalUserID, r.PathValue("id")), done)
}

// allowFolder havuza bağlanacak klasörü denetler. Telefon bilgisayardaki rastgele bir klasörü okutamaz.
func (s *server) allowFolder(w http.ResponseWriter, r *http.Request, folder string) bool {
	if folder == "" {
		return true
	}
	if !callerOf(r).local {
		writeError(w, http.StatusForbidden, "local_only")
		return false
	}
	if err := knowledge.CheckFolder(folder); err != nil {
		fail(w, err)
		return false
	}
	return true
}
