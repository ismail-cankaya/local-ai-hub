package api

import (
	"errors"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
)

type helperItem struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	SizeBytes int64  `json:"sizeBytes"`
	Installed bool   `json:"installed"`
}

func (s *server) listHelpers(w http.ResponseWriter, r *http.Request) {
	items := []helperItem{}
	for _, it := range s.Helpers.Items() {
		items = append(items, helperItem{it.ID, it.Kind, it.Size(), s.Helpers.Installed(it.ID)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "downloads": s.HelperDownloads.List()})
}

func (s *server) installHelper(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	switch err := s.HelperDownloads.Start(in.Name); {
	case errors.Is(err, library.ErrBadName):
		writeError(w, http.StatusBadRequest, "bad_model_name")
	case errors.Is(err, library.ErrBusy):
		writeError(w, http.StatusConflict, "download_busy")
	default:
		s.listHelpers(w, r)
	}
}

func (s *server) cancelHelper(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) {
		return
	}
	s.HelperDownloads.Cancel(in.Name)
	s.listHelpers(w, r)
}

func (s *server) removeHelper(w http.ResponseWriter, r *http.Request) {
	if err := s.Helpers.Remove(r.PathValue("id")); err != nil {
		writeError(w, http.StatusConflict, "helper_in_use") // çalışan programın dosyası silinemez
		return
	}
	s.listHelpers(w, r)
}
