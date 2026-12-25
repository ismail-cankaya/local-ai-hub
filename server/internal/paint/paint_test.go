package paint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func value(args []string, name string) string {
	if i := slices.Index(args, name); i >= 0 {
		return args[i+1]
	}
	return ""
}

// Test programı görsel programı yerine de geçer.
func TestMain(m *testing.M) {
	mode := os.Getenv("FAKE_SD")
	if mode == "" {
		os.Exit(m.Run())
	}
	fmt.Print("  |=====> | 398/398 - 1.2GB/s\r  |==> | 1/4 - 1.10s/it\r")
	switch mode {
	case "slow":
		time.Sleep(time.Minute)
	case "memory":
		fmt.Println("vk::Device::allocateMemory: ErrorOutOfDeviceMemory")
		os.Exit(1)
	}
	if value(os.Args, "-M") == "upscale" {
		f, _ := os.Open(value(os.Args, "-i"))
		img, _ := png.Decode(f)
		data, _ := encode(resize(img, 4*img.Bounds().Dx(), 4*img.Bounds().Dy()))
		_ = os.WriteFile(value(os.Args, "-o"), data, 0o600)
		return
	}
	prompt, _ := os.ReadFile(value(os.Args, "--prompt-file"))
	w, _ := strconv.Atoi(value(os.Args, "-W"))
	h, _ := strconv.Atoi(value(os.Args, "-H"))
	var b bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, w, h))
	copy(img.Pix, prompt)
	_ = png.Encode(&b, img)
	_ = os.WriteFile(value(os.Args, "-o"), b.Bytes(), 0o600)
}

func setup(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	self, _ := os.ReadFile(os.Args[0])
	for path, data := range map[string][]byte{"sd/build/sd-cli.exe": self, "z-image/model.gguf": nil} {
		path = filepath.Join(dir, path)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	gpu := make(chan struct{}, 1)
	s := New(st, helpers.New(dir, Catalog), func(ctx context.Context, fn func() error) error {
		select {
		case gpu <- struct{}{}:
			defer func() { <-gpu }()
			return fn()
		case <-ctx.Done():
			return ctx.Err()
		}
	}, func(context.Context) error { return nil })
	t.Cleanup(s.Shutdown)
	return s, st
}

func wait(t *testing.T, st *store.Store, id string, done func(store.Picture) bool) store.Picture {
	t.Helper()
	for range 3000 {
		p, err := st.Picture(context.Background(), store.LocalUserID, id)
		if err != nil {
			t.Fatal(err)
		}
		if done(p) {
			return p
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("beklenen duruma gelmedi")
	return store.Picture{}
}

func finished(p store.Picture) bool {
	return p.Status != store.StatusQueued && p.Status != store.StatusRunning
}

func TestPictureIsPaintedAndKept(t *testing.T) {
	t.Setenv("FAKE_SD", "ok")
	s, st := setup(t)
	p, err := s.Start(context.Background(), store.LocalUserID, Request{Prompt: " çayır ", Width: 256, Height: 320})
	if err != nil || p.Status != store.StatusQueued || p.Model != "z-image" || p.Seed == 0 {
		t.Fatal(p, err)
	}
	p = wait(t, st, p.ID, finished)
	if p.Status != store.StatusComplete || p.ImageID == "" {
		t.Fatalf("%+v", p)
	}
	// Yüklenmiş ama kullanılmayan görseller silinirken galeridekiler kalır.
	if err := st.PruneImages(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	mime, data, err := st.ReadImage(context.Background(), store.LocalUserID, p.ImageID)
	if err != nil || mime != "image/png" {
		t.Fatal(mime, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 256 || string(img.(*image.Gray).Pix[:7]) != "çayır" {
		t.Fatal("istem programa bozulmadan ulaşmadı", err)
	}
	if err := st.DeletePicture(context.Background(), store.LocalUserID, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ReadImage(context.Background(), store.LocalUserID, p.ImageID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("görsel silinmedi", err)
	}
}

func TestQueueProgressAndCancel(t *testing.T) {
	t.Setenv("FAKE_SD", "slow")
	s, st := setup(t)
	in := Request{Prompt: "a", Model: "z-image", Width: 256, Height: 256, Seed: 7}
	steps["z-image"] = 4
	defer func() { steps["z-image"] = 8 }()
	first, err := s.Start(context.Background(), store.LocalUserID, in)
	if err != nil {
		t.Fatal(err)
	}
	wait(t, st, first.ID, func(p store.Picture) bool { step, total := s.Progress(p.ID); return step == 1 && total == 4 })
	second, _ := s.Start(context.Background(), store.LocalUserID, in)
	time.Sleep(50 * time.Millisecond)
	if p, _ := st.Picture(context.Background(), store.LocalUserID, second.ID); p.Status != store.StatusQueued {
		t.Fatal("ikisi birden başladı")
	}
	s.Cancel(second.ID)
	s.Cancel(first.ID)
	for _, id := range []string{first.ID, second.ID} {
		if p := wait(t, st, id, finished); p.Status != store.StatusCancelled || p.ImageID != "" {
			t.Fatalf("%+v", p)
		}
	}
}

func TestFailuresAreExplained(t *testing.T) {
	t.Setenv("FAKE_SD", "memory")
	s, st := setup(t)
	p, err := s.Start(context.Background(), store.LocalUserID, Request{Prompt: "a", Width: 256, Height: 256})
	if err != nil {
		t.Fatal(err)
	}
	if p = wait(t, st, p.ID, finished); p.Status != store.StatusFailed || p.ErrorCode != "picture_memory" {
		t.Fatalf("%+v", p)
	}
	for _, bad := range []Request{{Prompt: " ", Width: 256, Height: 256}, {Prompt: "a", Width: 250, Height: 256}, {Prompt: "a", Width: 256, Height: 4096}, {Prompt: "a", Width: 256, Height: 256, Seed: -1}} {
		if _, err := s.Start(context.Background(), store.LocalUserID, bad); !errors.Is(err, ErrInput) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if _, err := s.Start(context.Background(), store.LocalUserID, Request{Prompt: "a", Model: "flux2-klein", Width: 256, Height: 256}); !errors.Is(err, ErrNotInstalled) {
		t.Error(err)
	}
}

func TestRestartMarksUnfinishedPictures(t *testing.T) {
	t.Setenv("FAKE_SD", "slow")
	s, st := setup(t)
	p, _ := s.Start(context.Background(), store.LocalUserID, Request{Prompt: "a", Width: 256, Height: 256})
	s.Shutdown()
	if p = wait(t, st, p.ID, finished); p.Status != store.StatusInterrupted {
		t.Fatalf("%+v", p)
	}
	left, _ := st.AddPicture(context.Background(), store.LocalUserID, store.Picture{Prompt: "a", Model: "z-image", Width: 256, Height: 256, Seed: 1})
	if err := st.InterruptRunning(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Picture(context.Background(), store.LocalUserID, left.ID); p.Status != store.StatusInterrupted {
		t.Fatalf("%+v", p)
	}
}
