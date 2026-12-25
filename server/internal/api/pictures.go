package api

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"strconv"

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
	writeJSON(w, http.StatusOK, map[string]any{"models": s.Paint.Models(), "pictures": items, "more": more})
}

func (s *server) startPicture(w http.ResponseWriter, r *http.Request) {
	var in paint.Request
	if !readJSON(w, r, &in) {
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
	_ = jpeg.Encode(w, shrink(src, thumbSide), &jpeg.Options{Quality: 85})
}

// shrink uzun kenarı side'a indirir; her nokta karşılığı olan alanın ortalamasıdır.
func shrink(src image.Image, side int) image.Image {
	b := src.Bounds()
	long := max(b.Dx(), b.Dy())
	if long <= side {
		return src
	}
	w, h := max(1, b.Dx()*side/long), max(1, b.Dy()*side/long)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		top, bottom := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for x := range w {
			var red, green, blue, n uint32
			for sy := top; sy < bottom; sy++ {
				for sx := b.Min.X + x*b.Dx()/w; sx < b.Min.X+(x+1)*b.Dx()/w; sx++ {
					r, g, b, _ := src.At(sx, sy).RGBA()
					red, green, blue, n = red+r>>8, green+g>>8, blue+b>>8, n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(red / n), uint8(green / n), uint8(blue / n), 255})
		}
	}
	return out
}
