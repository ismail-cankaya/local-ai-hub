package api

import (
	"context"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/export"
)

const (
	wordType   = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	slidesType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
)

// download metni istenen biçimde indirilecek dosya yapar (ADR-0042).
func (s *server) download(w http.ResponseWriter, r *http.Request, title, text string) {
	format := r.URL.Query().Get("format")
	var data []byte
	var err error
	kind := ""
	switch format {
	case "", "md":
		format, kind, data = "md", "text/markdown; charset=utf-8", []byte(text)
	case "docx":
		kind = wordType
		data, err = export.Word(title, text)
	case "pptx":
		kind = slidesType
		data, err = export.Slides(title, text)
	case "pdf":
		kind = "application/pdf"
		data, err = s.Print(r.Context(), export.Page(title, text))
	default:
		writeError(w, http.StatusBadRequest, "bad_format")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	name := strings.Trim(strings.Map(func(c rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, c) || c < ' ' {
			return '-'
		}
		return c
	}, title), " .")
	if name == "" {
		name = "belge"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + "." + format}))
	_, _ = w.Write(data)
}

func (s *server) exportArtifact(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a, _, err := s.Store.GetArtifact(r.Context(), userOf(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	if a.Language != "markdown" {
		writeError(w, http.StatusBadRequest, "bad_format")
		return
	}
	text := a.Content
	if n, _ := strconv.Atoi(r.URL.Query().Get("v")); n > 0 {
		v, err := s.Store.GetVersion(r.Context(), userOf(r).ID, id, n)
		if err != nil {
			fail(w, err)
			return
		}
		text = v.Content
	}
	s.download(w, r, a.Title, text)
}

// Printer HTML sayfayı PDF yapar.
type Printer func(ctx context.Context, page []byte) ([]byte, error)
