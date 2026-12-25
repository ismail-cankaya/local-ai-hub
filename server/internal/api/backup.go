package api

import (
	"errors"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listBackups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Backups()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"folder": s.Store.BackupDir(), "backups": list})
}

func (s *server) createBackup(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Store.Backup(r.Context(), store.BackupManual); err != nil {
		fail(w, err)
		return
	}
	s.listBackups(w, r)
}

func (s *server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	err := s.Store.PrepareRestore(r.Context(), in.Name)
	if errors.Is(err, store.ErrBadBackup) {
		writeError(w, http.StatusUnprocessableEntity, "bad_backup")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	s.Restart()
}
