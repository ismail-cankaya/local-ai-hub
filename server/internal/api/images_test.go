package api

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"
)

func pngBase64(t *testing.T, w, h int) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestImageUploadAndRead(t *testing.T) {
	h := chatServer(t, echoEngine{})
	img := call(t, h, "POST", "/api/v1/images", `{"data":"`+pngBase64(t, 30, 20)+`"}`, 200)["image"].(map[string]any)
	if img["width"] != 30.0 || img["height"] != 20.0 {
		t.Fatalf("%v", img)
	}
	w := do(h, "GET", "/api/v1/images/"+img["id"].(string), "", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
}

func TestImageUploadRefusesOtherFiles(t *testing.T) {
	h := chatServer(t, echoEngine{})
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>1</script></svg>`))
	for name, data := range map[string]string{"svg": svg, "boş": "", "bozuk": "%%%", "çok büyük": pngBase64(t, 5000, 10)} {
		if got := errorCode(call(t, h, "POST", "/api/v1/images", `{"data":"`+data+`"}`, 400)); got != "bad_image" {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestTooManyImagesAreRefused(t *testing.T) {
	h := chatServer(t, echoEngine{})
	id := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	got := call(t, h, "POST", "/api/v1/chats/"+id+"/messages", `{"content":"a","model":"m","images":["1","2","3","4","5"]}`, 400)
	if errorCode(got) != "too_many_images" {
		t.Fatalf("%v", got)
	}
}
