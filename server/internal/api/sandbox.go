package api

import (
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/sandbox"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const maxOutcome = 60 << 20 // beş dosya, base64

func (s *server) sandboxFrame(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-Fetch-Dest") != "iframe" {
		writeError(w, http.StatusForbidden, "frame_only")
		return
	}
	w.Header().Set("Content-Security-Policy", sandbox.CSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, sandbox.Frame)
}

func (s *server) claimJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.Sandbox.Claim(store.LocalUserID, r.PathValue("id"))
	respond(w, err, map[string]any{"job": job})
}

func (s *server) finishJob(w http.ResponseWriter, r *http.Request) {
	var out sandbox.Outcome
	if !readJSONUpTo(w, r, &out, maxOutcome) {
		return
	}
	respond(w, s.Sandbox.Finish(store.LocalUserID, r.PathValue("id"), out), map[string]any{"ok": true})
}

func (s *server) sandboxPackage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !slices.Contains(sandbox.Wheels(), name) {
		fail(w, store.ErrNotFound)
		return
	}
	path, err := s.Helpers.Find(sandbox.Packages, name)
	if err != nil {
		fail(w, store.ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, path)
}

// readCallFile aracın ürettiği dosyayı verir; resim olmayan her şey yalnızca indirilir.
func (s *server) readCallFile(w http.ResponseWriter, r *http.Request) {
	f, err := s.Store.ReadCallFile(r.Context(), store.LocalUserID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	kind := "attachment"
	if strings.HasPrefix(f.Mime, "image/") {
		kind = "inline"
	}
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Content-Type", f.Mime)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(kind, map[string]string{"filename": f.Name}))
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	_, _ = w.Write(f.Data)
}
