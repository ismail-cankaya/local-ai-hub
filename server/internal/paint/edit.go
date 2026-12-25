package paint

import (
	"bytes"
	"context"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	upscaler   = "upscaler"
	editModel  = "flux2-klein" // tarifle düzenleyebilen model
	workArea   = 1024 * 1024
	maxAspect  = 4
	maxUpscale = 2048 // büyütülecek görselin en uzun kenarı
	feather    = 6    // seçimin içinde yumuşatılan kenar, piksel
)

// source düzenlenecek görseli ve işlem sırasındaki boyutunu okur.
func (s *Service) source(ctx context.Context, userID, id string) (image.Image, error) {
	_, data, err := s.store.ReadImage(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInput
	}
	return img, nil
}

// workSize modelin istediği 16'nın katı kenarları, oranı koruyarak seçer.
func workSize(b image.Rectangle) (w, h int) {
	scale := math.Min(1, math.Sqrt(workArea/float64(b.Dx()*b.Dy())))
	side := func(n int) int { return min(maxSide, max(minSide, int(math.Round(float64(n)*scale/16))*16)) }
	return side(b.Dx()), side(b.Dy())
}

func resize(src image.Image, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
	return out
}

// blend seçilen alanda changed'i, dışında özgün pikselleri aynen kullanır. Geçiş yalnızca seçimin içinde yumuşar.
func blend(original, changed image.Image, mask image.Image) *image.NRGBA {
	b := original.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), original, b.Min, draw.Src)
	small := resize(changed, w, h)
	picked := image.NewGray(image.Rect(0, 0, w, h))
	draw.NearestNeighbor.Scale(picked, picked.Bounds(), mask, mask.Bounds(), draw.Src, nil)
	depth := depths(picked)
	for i, d := range depth {
		if d == 0 {
			continue
		}
		at, a := i*4, min(int(d), feather)
		for c := range 3 {
			out.Pix[at+c] = uint8((int(small.Pix[at+c])*a + int(out.Pix[at+c])*(feather-a)) / feather)
		}
		out.Pix[at+3] = 255
	}
	return out
}

// depths her seçili noktanın seçim kenarına uzaklığını feather'a kadar sayar; seçilmeyenler sıfırdır.
func depths(mask *image.Gray) []uint8 {
	w, h := mask.Rect.Dx(), mask.Rect.Dy()
	out := make([]uint8, w*h)
	near := func(x, y int) uint8 { // görselin dışı seçili sayılır: kenarda geçiş gerekmez
		if x < 0 || y < 0 || x >= w || y >= h {
			return feather
		}
		return out[y*w+x]
	}
	for y := range h {
		for x := range w {
			if mask.GrayAt(x, y).Y >= 128 {
				out[y*w+x] = min(feather, 1+min(near(x-1, y), near(x, y-1)))
			}
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			if d := out[y*w+x]; d > 0 {
				out[y*w+x] = min(d, 1+min(near(x+1, y), near(x, y+1)))
			}
		}
	}
	return out
}

func decodeMask(data []byte) (image.Image, error) {
	info, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || info.Width > 4096 || info.Height > 4096 {
		return nil, ErrInput
	}
	mask, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInput
	}
	b := mask.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.GrayModel.Convert(mask.At(x, y)).(color.Gray).Y >= 128 {
				return mask, nil
			}
		}
	}
	return nil, ErrInput // hiçbir yer seçilmemiş
}

func encode(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

func writePNG(path string, img image.Image) error {
	data, err := encode(img)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (s *Service) edit(ctx context.Context, userID, dir string, p store.Picture, mask image.Image) ([]byte, error) {
	original, err := s.source(ctx, userID, p.SourceID)
	if err != nil {
		return nil, err
	}
	w, h := workSize(original.Bounds())
	in := filepath.Join(dir, "in.png")
	if err := writePNG(in, resize(original, w, h)); err != nil {
		return nil, err
	}
	data, err := s.create(ctx, dir, p, w, h, "-r", in)
	if err != nil || mask == nil {
		return data, err
	}
	changed, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return encode(blend(original, changed, mask))
}

// upscale görseli iki katına çıkarır: model dört kat büyütür, sonuç yarıya indirilir.
func (s *Service) upscale(ctx context.Context, userID, dir string, p store.Picture) ([]byte, error) {
	original, err := s.source(ctx, userID, p.SourceID)
	if err != nil {
		return nil, err
	}
	exe, err := s.install.Find(program, "sd-cli.exe")
	if err != nil {
		return nil, ErrNotInstalled
	}
	model, err := s.install.Find(upscaler, "model.safetensors")
	if err != nil {
		return nil, ErrNotInstalled
	}
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	if err := writePNG(in, original); err != nil {
		return nil, err
	}
	data, err := s.execute(ctx, p.ID, 0, exe, out, []string{"-M", "upscale", "--upscale-model", model, "-i", in, "--disable-image-metadata", "-o", out})
	if err != nil {
		return nil, err
	}
	large, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := original.Bounds()
	return encode(resize(large, 2*b.Dx(), 2*b.Dy()))
}

// checkSource düzenleme ve büyütme isteğini denetler, boyutları kaynaktan alır.
func (s *Service) checkSource(ctx context.Context, userID string, in *Request) (mask image.Image, err error) {
	img, err := s.source(ctx, userID, in.Source)
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w > maxAspect*h || h > maxAspect*w {
		return nil, ErrInput
	}
	if in.Kind == KindUpscale {
		if !s.install.Installed(program) || !s.install.Installed(upscaler) {
			return nil, ErrNotInstalled
		}
		if max(w, h) > maxUpscale {
			return nil, ErrInput
		}
		in.Model, in.Width, in.Height, in.Seed = upscaler, 2*w, 2*h, 0
		return nil, nil
	}
	in.Model = editModel
	in.Width, in.Height = workSize(img.Bounds())
	if len(in.Mask) > 0 {
		if mask, err = decodeMask(in.Mask); err != nil {
			return nil, err
		}
	}
	return mask, s.check(in)
}
