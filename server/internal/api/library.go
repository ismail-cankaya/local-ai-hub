package api

import (
	"errors"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
)

func (s *server) listDownloads(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"downloads": s.Downloads.List()})
}

func (s *server) startDownload(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	switch err := s.Downloads.Start(in.Name); {
	case errors.Is(err, library.ErrBadName):
		writeError(w, http.StatusBadRequest, "bad_model_name")
	case errors.Is(err, library.ErrBusy):
		writeError(w, http.StatusConflict, "download_busy")
	default:
		s.listDownloads(w, r)
	}
}

func (s *server) cancelDownload(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	s.Downloads.Cancel(in.Name)
	s.listDownloads(w, r)
}

func (s *server) deleteModel(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !requireModel(w, name) {
		return
	}
	if err := s.ModelStore.Delete(r.Context(), name); err != nil {
		code := runs.ErrorCode(err)
		status := http.StatusBadGateway
		if code == "model_not_found" {
			status = http.StatusNotFound
		}
		writeError(w, status, code)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
