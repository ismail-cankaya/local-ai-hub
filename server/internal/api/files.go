package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const maxFiles = 5 // bir mesajda

func (s *server) addFile(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Data string }
	if !readJSONUpTo(w, r, &in, documents.MaxBytes*3/2) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_broken")
		return
	}
	parts, err := documents.Extract(r.Context(), in.Name, data)
	if err != nil {
		fail(w, err)
		return
	}
	f, err := s.Store.AddFile(r.Context(), store.LocalUserID, fileName(in.Name), int64(len(data)), storeParts(parts))
	respond(w, err, map[string]any{"file": f})
}

func (s *server) readFile(w http.ResponseWriter, r *http.Request) {
	f, parts, err := s.Store.ReadFile(r.Context(), store.LocalUserID, r.PathValue("id"))
	respond(w, err, map[string]any{"file": f, "parts": parts})
}

func storeParts(parts []documents.Part) []store.FilePart {
	out := make([]store.FilePart, len(parts))
	for i, p := range parts {
		out[i] = store.FilePart{Label: p.Label, Text: p.Text}
	}
	return out
}

// fileName klasörleri ve satır sonlarını atar; ad modele de gider.
func fileName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Join(strings.Fields(name), " ")
	for utf8.RuneCountInString(name) > 120 {
		_, n := utf8.DecodeRuneInString(name)
		name = name[n:] // uzantı sonda kalsın
	}
	if name == "" {
		return "dosya"
	}
	return name
}

// fileError dosya hatasının arayüzdeki kodunu verir.
func fileError(err error) (string, bool) {
	for code, want := range map[string]error{
		"file_unsupported": documents.ErrUnsupported, "file_broken": documents.ErrBroken, "file_locked": documents.ErrLocked,
		"file_no_text": documents.ErrNoText, "file_too_big": documents.ErrTooBig,
	} {
		if errors.Is(err, want) {
			return code, true
		}
	}
	return "", false
}
