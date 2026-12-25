package api

import (
	"html"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/artifacts"
)

const (
	maxArtifact        = 200_000 // karakter
	maxArtifactRequest = 2000

	// Önizlemenin kendi kökeni yoktur ve hiçbir yere bağlanamaz (ADR-0020).
	previewCSP = "sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:; media-src data: blob:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"
)

func (s *server) addArtifact(w http.ResponseWriter, r *http.Request) {
	var in struct{ ChatID, Title, Language, Content string }
	if !readJSON(w, r, &in) || !requireText(w, maxArtifact, in.Content) || !requireText(w, 200, in.Title) || !requireText(w, 40, in.Language) {
		return
	}
	a, err := s.Store.AddArtifact(r.Context(), userOf(r).ID, in.ChatID, in.Title, in.Language, in.Content)
	respond(w, err, map[string]any{"artifact": a})
}

func (s *server) listArtifacts(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.GetChat(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	list, err := s.Store.ListArtifacts(r.Context(), userOf(r).ID, c.ID)
	respond(w, err, map[string]any{"artifacts": list})
}

func (s *server) getArtifact(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	edit := s.Artifacts.State(id) // önce durum: bitmiş görünen düzenlemenin sürümü de okunur
	a, versions, err := s.Store.GetArtifact(r.Context(), userOf(r).ID, id)
	respond(w, err, map[string]any{"artifact": a, "versions": versions, "edit": edit})
}

func (s *server) getVersion(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.PathValue("n"))
	v, err := s.Store.GetVersion(r.Context(), userOf(r).ID, r.PathValue("id"), n)
	respond(w, err, map[string]any{"version": v})
}

func (s *server) addVersion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Base          int
		Content, Note string
	}
	if !readJSON(w, r, &in) || !requireText(w, maxArtifact, in.Content) {
		return
	}
	if utf8.RuneCountInString(in.Note) > maxArtifactRequest {
		writeError(w, http.StatusBadRequest, "text_too_long")
		return
	}
	if _, err := s.Store.AddVersion(r.Context(), userOf(r).ID, r.PathValue("id"), in.Base, in.Content, in.Note); err != nil {
		fail(w, err)
		return
	}
	s.getArtifact(w, r)
}

func (s *server) editArtifact(w http.ResponseWriter, r *http.Request) {
	var in artifacts.Edit
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) || !requireText(w, maxArtifactRequest, in.Request) {
		return
	}
	if err := s.Store.Allow(r.Context(), userOf(r).ID, in.Model); err != nil {
		fail(w, err)
		return
	}
	if err := s.Artifacts.Start(r.Context(), userOf(r).ID, r.PathValue("id"), in); err != nil {
		fail(w, err)
		return
	}
	s.count(r)
	s.getArtifact(w, r)
}

func (s *server) cancelEdit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, _, err := s.Store.GetArtifact(r.Context(), userOf(r).ID, id); err != nil {
		fail(w, err)
		return
	}
	s.Artifacts.Cancel(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) deleteArtifact(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteArtifact(r.Context(), userOf(r).ID, r.PathValue("id")), map[string]any{"ok": true})
}

// previewArtifact modelin yazdığı sayfayı yalnızca çerçeve içinde ve kapalı kipte açar.
func (s *server) previewArtifact(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-Fetch-Dest") != "iframe" {
		writeError(w, http.StatusForbidden, "frame_only")
		return
	}
	id := r.PathValue("id")
	a, _, err := s.Store.GetArtifact(r.Context(), userOf(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("v"))
	v, err := s.Store.GetVersion(r.Context(), userOf(r).ID, id, n)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Security-Policy", previewCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, previewPage(a.Language, v.Content))
}

func previewPage(language, content string) string {
	if language != "mermaid" {
		return content
	}
	return `<!doctype html><meta charset="utf-8"><style>body{margin:16px;font-family:system-ui,sans-serif}svg{max-width:100%;height:auto}</style>` +
		`<pre class="mermaid">` + html.EscapeString(content) + `</pre><script src="/vendor/mermaid.js"></script>` +
		`<script>mermaid.initialize({startOnLoad:false,securityLevel:"strict"});mermaid.run().catch(function(e){document.body.textContent="Diyagram çizilemedi: "+(e.message||e)})</script>`
}
