package paint

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func photo(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), uint8(x * y), 255})
		}
	}
	return img
}

func pngOf(img image.Image) []byte {
	data, _ := encode(img)
	return data
}

func install(t *testing.T, s *Service, path string) {
	t.Helper()
	path = filepath.Join(s.install.Dir(), path)
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOnlySelectedAreaChanges(t *testing.T) {
	t.Setenv("FAKE_SD", "ok")
	s, st := setup(t)
	ctx := context.Background()
	original := photo(500, 300)
	src, err := st.AddImage(ctx, store.LocalUserID, "image/png", 500, 300, pngOf(original))
	if err != nil {
		t.Fatal(err)
	}
	mask := image.NewGray(image.Rect(0, 0, 500, 300))
	for y := 100; y < 200; y++ {
		for x := 50; x < 250; x++ {
			mask.SetGray(x, y, color.Gray{255})
		}
	}
	in := Request{Kind: KindEdit, Source: src.ID, Prompt: "arka planı sil", Mask: pngOf(mask)}
	if _, err := s.Start(ctx, store.LocalUserID, in); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
	install(t, s, "flux2-klein/model.gguf")
	p, err := s.Start(ctx, store.LocalUserID, in)
	if err != nil {
		t.Fatal(err)
	}
	if p = wait(t, st, p.ID, finished); p.Status != store.StatusComplete || p.SourceID != src.ID || p.Kind != KindEdit {
		t.Fatalf("%+v", p)
	}
	_, data, _ := st.ReadImage(ctx, store.LocalUserID, p.ImageID)
	got, err := png.Decode(bytes.NewReader(data))
	if err != nil || got.Bounds() != original.Bounds() {
		t.Fatal(err, got.Bounds())
	}
	changed := 0
	for y := range 300 {
		for x := range 500 {
			same := color.NRGBAModel.Convert(got.At(x, y)) == original.NRGBAAt(x, y)
			if inside := x >= 50 && x < 250 && y >= 100 && y < 200; !inside && !same {
				t.Fatalf("seçilmeyen nokta değişti: %d,%d", x, y)
			} else if !same {
				changed++
			}
		}
	}
	if changed < 15000 {
		t.Fatal("seçilen alan değişmedi", changed)
	}

	// Düzenleme silinince, yüklenen özgün görsel başka yerde kullanılmıyorsa o da gider.
	if err := st.DeletePicture(ctx, store.LocalUserID, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ReadImage(ctx, store.LocalUserID, src.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestOriginalSurvivesWhileAnEditUsesIt(t *testing.T) {
	_, st := setup(t)
	ctx := context.Background()
	first, _ := st.AddPicture(ctx, store.LocalUserID, store.Picture{Prompt: "a"})
	if err := st.FinishPicture(ctx, store.LocalUserID, first.ID, store.StatusComplete, "", 0, pngOf(photo(256, 256)), 256, 256); err != nil {
		t.Fatal(err)
	}
	first, _ = st.Picture(ctx, store.LocalUserID, first.ID)
	if _, err := st.AddPicture(ctx, store.LocalUserID, store.Picture{Prompt: "b", Kind: KindEdit, SourceID: first.ImageID}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeletePicture(ctx, store.LocalUserID, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ReadImage(ctx, store.LocalUserID, first.ImageID); err != nil {
		t.Fatal("düzenlemenin aslı silindi", err)
	}
}

func TestUpscaleDoublesTheSize(t *testing.T) {
	t.Setenv("FAKE_SD", "ok")
	s, st := setup(t)
	install(t, s, "upscaler/model.safetensors")
	ctx := context.Background()
	src, _ := st.AddImage(ctx, store.LocalUserID, "image/png", 300, 200, pngOf(photo(300, 200)))
	p, err := s.Start(ctx, store.LocalUserID, Request{Kind: KindUpscale, Source: src.ID})
	if err != nil {
		t.Fatal(err)
	}
	if p = wait(t, st, p.ID, finished); p.Status != store.StatusComplete || p.Width != 600 || p.Height != 400 {
		t.Fatalf("%+v", p)
	}
	big, _ := st.AddImage(ctx, store.LocalUserID, "image/png", 2100, 900, pngOf(photo(2100, 900)))
	thin, _ := st.AddImage(ctx, store.LocalUserID, "image/png", 1000, 100, pngOf(photo(1000, 100)))
	for _, id := range []string{big.ID, thin.ID} {
		if _, err := s.Start(ctx, store.LocalUserID, Request{Kind: KindUpscale, Source: id}); !errors.Is(err, ErrInput) {
			t.Error(err)
		}
	}
	if _, err := s.Start(ctx, "baskasi", Request{Kind: KindUpscale, Source: src.ID}); !errors.Is(err, store.ErrNotFound) {
		t.Error("başkasının görseli açıldı", err)
	}
}

func TestEmptySelectionIsRejected(t *testing.T) {
	if _, err := decodeMask(pngOf(image.NewGray(image.Rect(0, 0, 9, 9)))); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
}
