package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/update"
)

func (s *server) updateState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Updates.State())
}

func (s *server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	s.replyUpdate(w, r, s.Updates.Check(r.Context()))
}

func (s *server) installUpdate(w http.ResponseWriter, r *http.Request) {
	s.replyUpdate(w, r, s.Updates.Install())
}

func (s *server) replyUpdate(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		s.updateState(w, r)
		return
	}
	code := update.Code(err)
	if code == "internal" {
		fail(w, err)
		return
	}
	writeError(w, http.StatusConflict, code)
}

// appInfo servisin yanında gelen Android uygulamasını söyler; yoksa sürüm boştur.
func (s *server) appInfo(w http.ResponseWriter, _ *http.Request) {
	_, version, size := s.Updates.App()
	writeJSON(w, http.StatusOK, map[string]any{"version": version, "sizeBytes": size})
}

func (s *server) appFile(w http.ResponseWriter, r *http.Request) {
	path, _, _ := s.Updates.App()
	if path == "" {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="`+update.AppFile+`"`)
	http.ServeFile(w, r, path)
}
