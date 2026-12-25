package api

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"strconv"

	"golang.org/x/image/draw"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/paint"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	picturesPerPage = 40
	thumbSide       = 480
)

type pictureItem struct {
	store.Picture
	Step  int `json:"step,omitempty"`
	Steps int `json:"steps,omitempty"`
}

func (s *server) listPictures(w http.ResponseWriter, r *http.Request) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	list, err := s.Store.Pictures(r.Context(), store.LocalUserID, before, picturesPerPage+1)
	if err != nil {
		fail(w, err)
		return
	}
	more := len(list) > picturesPerPage
	items := []pictureItem{}
	for _, p := range list[:min(len(list), picturesPerPage)] {
		step, steps := s.Paint.Progress(p.ID)
		items = append(items, pictureItem{p, step, steps})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": s.Paint.Models(), "canEdit": s.Paint.Can(paint.KindEdit), "canUpscale": s.Paint.Can(paint.KindUpscale), "pictures": items, "more": more})
}

func (s *server) startPicture(w http.ResponseWriter, r *http.Request) {
	var in paint.Request
	if !readJSONUpTo(w, r, &in, maxImageBytes) { // seçim PNG'si de gelir
		return
	}
	p, err := s.Paint.Start(r.Context(), store.LocalUserID, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"picture": p})
}

func (s *server) cancelPicture(w http.ResponseWriter, r *http.Request) {
	s.Paint.Cancel(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) deletePicture(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.Picture(r.Context(), store.LocalUserID, r.PathValue("id"))
	if err == nil && (p.Status == store.StatusQueued || p.Status == store.StatusRunning) {
		writeError(w, http.StatusConflict, "picture_running")
		return
	}
	if err == nil {
		err = s.Store.DeletePicture(r.Context(), store.LocalUserID, p.ID)
	}
	respond(w, err, map[string]any{"ok": true})
}

// thumbnail galeri için küçük bir JPEG verir; uzak bağlantıda özgün PNG'ler ağır kalır.
func (s *server) thumbnail(w http.ResponseWriter, r *http.Request) {
	_, data, err := s.Store.ReadImage(r.Context(), store.LocalUserID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	b := src.Bounds()
	if long := max(b.Dx(), b.Dy()); long > thumbSide {
		small := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*thumbSide/long), max(1, b.Dy()*thumbSide/long)))
		draw.BiLinear.Scale(small, small.Bounds(), src, b, draw.Src, nil)
		src = small
	}
	_ = jpeg.Encode(w, src, &jpeg.Options{Quality: 85})
}
