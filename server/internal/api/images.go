package api

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	maxImageBytes = 5 << 20
	maxImageSide  = 4096
	maxImages     = 4 // bir mesajda
)

func (s *server) addImage(w http.ResponseWriter, r *http.Request) {
	var in struct{ Data string }
	if !readJSONUpTo(w, r, &in, maxImageBytes*3/2) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(data) > maxImageBytes {
		writeError(w, http.StatusBadRequest, "bad_image")
		return
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || info.Width < 1 || info.Height < 1 || info.Width > maxImageSide || info.Height > maxImageSide {
		writeError(w, http.StatusBadRequest, "bad_image")
		return
	}
	img, err := s.Store.AddImage(r.Context(), store.LocalUserID, "image/"+format, info.Width, info.Height, data)
	respond(w, err, map[string]any{"image": img})
}

func (s *server) readImage(w http.ResponseWriter, r *http.Request) {
	mime, data, err := s.Store.ReadImage(r.Context(), store.LocalUserID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	_, _ = w.Write(data)
}
