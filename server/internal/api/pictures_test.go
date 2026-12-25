package api

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func fakePicture(args []string) {
	img := image.NewRGBA(image.Rect(0, 0, 960, 640))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	img.Set(0, 0, color.Black)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	_ = os.WriteFile(args[slices.Index(args, "-o")+1], b.Bytes(), 0o600)
}

func TestPictures(t *testing.T) {
	h, dir := chatServerIn(t, echoEngine{}, 0)
	const settings = `{"prompt":"bir kedi","width":960,"height":640,"seed":5}`
	if got := call(t, h, "POST", "/api/v1/pictures", settings, 409); errorCode(got) != "paint_missing" {
		t.Fatal(got)
	}
	t.Setenv("FAKE_SD", "1")
	self, _ := os.ReadFile(os.Args[0])
	for path, data := range map[string][]byte{"sd/sd-cli.exe": self, "flux2-klein/model.gguf": nil} {
		path = filepath.Join(dir, "helpers", path)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	id := call(t, h, "POST", "/api/v1/pictures", settings, 202)["picture"].(map[string]any)["id"].(string)
	var p map[string]any
	for range 3000 {
		p = call(t, h, "GET", "/api/v1/pictures", "", 200)["pictures"].([]any)[0].(map[string]any)
		if p["status"] == "complete" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if p["imageId"] == nil || p["seed"] != 5.0 || p["model"] != "flux2-klein" {
		t.Fatal(p)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:7410/api/v1/images/"+p["imageId"].(string)+"/thumbnail", nil))
	small, err := jpeg.Decode(w.Body)
	if err != nil || small.Bounds().Dx() != 480 || small.Bounds().Dy() != 320 {
		t.Fatal(err)
	}
	if r, _, _, _ := small.At(200, 200).RGBA(); r>>8 < 250 {
		t.Fatal("küçük görselin rengi bozuk", r>>8)
	}
	call(t, h, "DELETE", "/api/v1/pictures/"+id, "{}", 200)
	call(t, h, "GET", "/api/v1/images/"+p["imageId"].(string)+"/thumbnail", "", 404)
	if got := call(t, h, "POST", "/api/v1/pictures", `{"prompt":"","width":960,"height":640}`, 400); errorCode(got) != "bad_picture_settings" {
		t.Fatal(got)
	}
}
