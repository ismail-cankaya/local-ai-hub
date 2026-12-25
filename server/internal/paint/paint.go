// Package paint görsel üretir (ADR-0027). Program her görsel için açılıp kapanır, ekran kartı belleğini tutmaz.
package paint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var (
	ErrNotInstalled = errors.New("görsel programı ya da modeli kurulu değil")
	ErrInput        = errors.New("görsel ayarı geçersiz")
	ErrFull         = errors.New("görsel sırası dolu")
	ErrFailed       = errors.New("görsel üretilemedi")
	ErrMemory       = errors.New("ekran kartı belleği yetmedi")
	ErrClosed       = errors.New("servis kapanıyor")

	errCancelled = errors.New("kullanıcı durdurdu")
)

const (
	program = "sd"
	timeout = 30 * time.Minute

	MaxQueue  = 20
	MaxPrompt = 4000
	minSide   = 256
	maxSide   = 1536
)

const (
	sdRelease = "https://github.com/leejet/stable-diffusion.cpp/releases/download/master-1307-0a45f1e/"
	hf        = "https://huggingface.co/"
)

// Metin okuyucu iki modelde de aynıdır.
var encoder = helpers.File{Name: "encoder.gguf", URL: hf + "unsloth/Qwen3-4B-GGUF/resolve/22c9fc8a8c7700b76a1789366280a6a5a1ad1120/Qwen3-4B-Q4_K_M.gguf",
	SHA256: "f6f851777709861056efcdad3af01da38b31223a3ba26e61a4f8bf3a2195813a", Size: 2497281312}

// Catalog kurulabilecek program ve modellerdir; ilk kurulu model varsayılandır.
var Catalog = []helpers.Item{
	{ID: program, Kind: "image-program", Files: []helpers.File{{URL: sdRelease + "sd-master-0a45f1e-bin-win-vulkan-x64.zip", SHA256: "c5243240d92027d2b59e835e8e863d83bfad5494b2ba551707189767ef56b8f8", Size: 32977078, Archive: true}}},
	{ID: "flux2-klein", Kind: "image-model", Files: []helpers.File{
		{Name: "model.gguf", URL: hf + "leejet/FLUX.2-klein-4B-GGUF/resolve/3b1f5a9dc3abb32238b053aeb3d823c30afdacbd/flux-2-klein-4b-Q4_0.gguf", SHA256: "d1023499ef3f2f82ff7c50e6778495195c1b6cc34835741778868428111f9ff4", Size: 2460378560},
		encoder,
		{Name: "vae.safetensors", URL: hf + "Comfy-Org/flux2-klein-4B/resolve/5b3abca5c0dc1ecd4eaf3340868d09063fc1c965/split_files/vae/flux2-vae.safetensors", SHA256: "868fe7b343cc8f3a19dbcfcafbc3d5f888802be3f89bd81b65b3621a066ce8f3", Size: 336211292},
	}},
	{ID: "z-image", Kind: "image-model", Files: []helpers.File{
		{Name: "model.gguf", URL: hf + "leejet/Z-Image-Turbo-GGUF/resolve/c61c0e422dc8b541b7548cf33a4ef8302b0f8085/z_image_turbo-Q4_K.gguf", SHA256: "14b375ab4f226bc5378f68f37e899ef3c2242b8541e61e2bc1aff40976086fbd", Size: 3864250304},
		encoder,
		{Name: "vae.safetensors", URL: hf + "Comfy-Org/z_image_turbo/resolve/6fc90a3b1b653e935a0d175e260736de25b84df5/split_files/vae/ae.safetensors", SHA256: "afc8e28272cd15db3919bacdb6918ce9c1ed22e96cb12c4d5ed0fba823529e38", Size: 335304388},
	}},
	{ID: upscaler, Kind: "image-upscaler", Files: []helpers.File{{Name: "model.safetensors", URL: hf + "Comfy-Org/Real-ESRGAN_repackaged/resolve/5fd49b7b278836f48af63ecd314d0f98ab336105/RealESRGAN_x4plus.safetensors", SHA256: "37f9a931c215f040aa6d50f711f2cb115f713c46df1d0d6469a8bd7bfe9a60bb", Size: 66857836}}},
}

// Görsel işlerinin türleri.
const (
	KindCreate  = "create"
	KindEdit    = "edit"
	KindUpscale = "upscale"
)

var steps = map[string]int{"flux2-klein": 4, "z-image": 8}

type Service struct {
	store     *store.Store
	install   *helpers.Installer
	exclusive func(context.Context, func() error) error // ekran kartı sırası
	release   func(context.Context) error               // sohbet modelini karttan indirir
	command   func(ctx context.Context, name string, args ...string) *exec.Cmd

	mu     sync.Mutex
	closed bool
	jobs   map[string]*job
	wg     sync.WaitGroup
}

type job struct {
	cancel      context.CancelCauseFunc
	step, total int
}

func New(st *store.Store, in *helpers.Installer, exclusive func(context.Context, func() error) error, release func(context.Context) error) *Service {
	return &Service{store: st, install: in, exclusive: exclusive, release: release, command: exec.CommandContext, jobs: map[string]*job{}}
}

// Can kurulu olanlarla yapılabilen işlerdir.
func (s *Service) Can(kind string) bool {
	need := map[string]string{KindEdit: editModel, KindUpscale: upscaler}[kind]
	return s.install.Installed(program) && s.install.Installed(need)
}

// Models kurulu modellerdir; program yoksa boştur.
func (s *Service) Models() []string {
	out := []string{}
	if !s.install.Installed(program) {
		return out
	}
	for _, it := range s.install.Items() {
		if it.Kind == "image-model" && s.install.Installed(it.ID) {
			out = append(out, it.ID)
		}
	}
	return out
}

type Request struct {
	Kind   string // boş: create
	Source string // düzenlenecek ya da büyütülecek görsel
	Mask   []byte // PNG, beyaz yerler değişir; boş: bütün görsel
	Prompt string
	Model  string // boş: ilk kurulu
	Width  int
	Height int
	Seed   int64 // sıfır: rastgele
}

func (s *Service) check(in *Request) error {
	in.Prompt = strings.TrimSpace(in.Prompt)
	models := s.Models()
	if len(models) == 0 {
		return ErrNotInstalled
	}
	if in.Model == "" {
		in.Model = models[0]
	}
	if in.Seed == 0 {
		in.Seed = 1 + rand.Int64N(1<<31-1)
	}
	side := func(n int) bool { return n >= minSide && n <= maxSide && n%16 == 0 }
	if in.Prompt == "" || len([]rune(in.Prompt)) > MaxPrompt || !side(in.Width) || !side(in.Height) || in.Seed < 0 || in.Seed >= 1<<31 {
		return ErrInput
	}
	for _, m := range models {
		if m == in.Model {
			return nil
		}
	}
	return ErrNotInstalled
}

// Start görseli sıraya koyar ve hemen döner.
func (s *Service) Start(ctx context.Context, userID string, in Request) (store.Picture, error) {
	var mask image.Image
	var err error
	switch in.Kind {
	case "", KindCreate:
		in.Kind, in.Source = KindCreate, ""
		err = s.check(&in)
	case KindEdit, KindUpscale:
		mask, err = s.checkSource(ctx, userID, &in)
	default:
		err = ErrInput
	}
	if err != nil {
		return store.Picture{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.closed:
		return store.Picture{}, ErrClosed
	case len(s.jobs) >= MaxQueue:
		return store.Picture{}, ErrFull
	}
	p, err := s.store.AddPicture(ctx, userID, store.Picture{Kind: in.Kind, SourceID: in.Source, Prompt: in.Prompt, Model: in.Model, Width: in.Width, Height: in.Height, Seed: in.Seed})
	if err != nil {
		return p, err
	}
	work, cancel := context.WithCancelCause(context.Background())
	s.jobs[p.ID] = &job{cancel: cancel}
	s.wg.Add(1)
	go s.run(work, userID, p, mask)
	return p, nil
}

func (s *Service) run(ctx context.Context, userID string, p store.Picture, mask image.Image) {
	defer s.wg.Done()
	var data []byte
	var took time.Duration
	err := s.exclusive(ctx, func() (err error) {
		if err := s.store.StartPicture(ctx, p.ID); err != nil {
			return err
		}
		if err := s.release(ctx); err != nil {
			slog.Warn("sohbet modeli karttan indirilemedi", "hata", err) // üretim yavaşlar ama yürür
		}
		started := time.Now()
		data, err = s.paint(ctx, userID, p, mask)
		took = time.Since(started)
		return err
	})
	status, code := store.StatusComplete, ""
	switch cause := context.Cause(ctx); {
	case err == nil:
	case errors.Is(cause, errCancelled):
		status = store.StatusCancelled
	case errors.Is(cause, ErrClosed):
		status = store.StatusInterrupted
	default:
		status, code = store.StatusFailed, "picture_failed"
		if errors.Is(err, ErrMemory) {
			code = "picture_memory"
		}
		slog.Error("görsel üretilemedi", "görsel", p.ID, "hata", err)
	}
	width, height := p.Width, p.Height
	if info, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
		width, height = info.Width, info.Height
	}
	if err := s.store.FinishPicture(context.Background(), userID, p.ID, status, code, took, data, width, height); err != nil {
		slog.Error("görsel kaydedilemedi", "görsel", p.ID, "hata", err)
	}
	s.mu.Lock()
	s.jobs[p.ID].cancel(nil)
	delete(s.jobs, p.ID)
	s.mu.Unlock()
}

var stepLine = regexp.MustCompile(`\b(\d+)/(\d+) - `)

func (s *Service) paint(ctx context.Context, userID string, p store.Picture, mask image.Image) ([]byte, error) {
	dir, err := os.MkdirTemp("", "hub-picture")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	switch p.Kind {
	case KindEdit:
		return s.edit(ctx, userID, dir, p, mask)
	case KindUpscale:
		return s.upscale(ctx, userID, dir, p)
	}
	return s.create(ctx, dir, p, p.Width, p.Height)
}

func (s *Service) create(ctx context.Context, dir string, p store.Picture, width, height int, more ...string) ([]byte, error) {
	exe, err := s.install.Find(program, "sd-cli.exe")
	if err != nil {
		return nil, ErrNotInstalled
	}
	model, err := s.install.Find(p.Model, "model.gguf")
	if err != nil {
		return nil, ErrNotInstalled
	}
	prompt, out := filepath.Join(dir, "prompt.txt"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(prompt, []byte(p.Prompt), 0o600); err != nil {
		return nil, err
	}
	total := steps[p.Model]
	args := []string{"--diffusion-model", model, "--llm", filepath.Join(filepath.Dir(model), "encoder.gguf"), "--vae", filepath.Join(filepath.Dir(model), "vae.safetensors"),
		"--prompt-file", prompt, "-W", strconv.Itoa(width), "-H", strconv.Itoa(height), "--seed", strconv.FormatInt(p.Seed, 10),
		"--steps", strconv.Itoa(total), "--cfg-scale", "1.0", "--sampling-method", "euler", "--disable-image-metadata", "-o", out}
	return s.execute(ctx, p.ID, total, exe, out, append(args, more...))
}

// execute programı çalıştırır, adımları izler ve yazdığı görseli okur.
func (s *Service) execute(ctx context.Context, id string, total int, exe, out string, args []string) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	said, err := helpers.RunWatching(s.command(limited, exe, args...), func(line string) {
		// Model yüklenirken de çubuk çizilir; toplamı adım sayısı olan çubuk üretimdir.
		if m := stepLine.FindStringSubmatch(line); m != nil && total > 0 && m[2] == strconv.Itoa(total) {
			step, _ := strconv.Atoi(m[1])
			s.mu.Lock()
			s.jobs[id].step, s.jobs[id].total = step, total
			s.mu.Unlock()
		}
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	data, readErr := os.ReadFile(out)
	if err == nil {
		err = readErr
	}
	if err == nil {
		if _, err = png.DecodeConfig(bytes.NewReader(data)); err == nil {
			return data, nil
		}
	}
	tail := string(said[max(0, len(said)-2000):])
	kind := ErrFailed
	if low := strings.ToLower(string(said)); strings.Contains(low, "outofdevicememory") || strings.Contains(low, "out of memory") || strings.Contains(low, "failed to allocate") {
		kind = ErrMemory
	}
	return nil, fmt.Errorf("%w: %v: %s", kind, err, tail)
}

// Progress süren görselin kaçıncı adımda olduğudur; model yüklenirken sıfırdır.
func (s *Service) Progress(id string) (step, total int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		return j.step, j.total
	}
	return 0, 0
}

func (s *Service) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.jobs[id]; j != nil {
		j.cancel(errCancelled)
	}
}

func (s *Service) Shutdown() {
	s.mu.Lock()
	s.closed = true
	for _, j := range s.jobs {
		j.cancel(ErrClosed)
	}
	s.mu.Unlock()
	s.wg.Wait()
}
