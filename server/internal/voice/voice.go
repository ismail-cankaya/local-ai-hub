// Package voice metni bu bilgisayarda seslendirir (ADR-0025).
package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var (
	ErrNotInstalled = errors.New("seslendirme programı ya da sesi kurulu değil")
	ErrSettings     = errors.New("ses ayarı geçersiz")
	ErrFailed       = errors.New("metin seslendirilemedi")
)

const (
	program     = "sherpa"
	settingsKey = "voice"
	timeout     = 2 * time.Minute

	// 2.0 ve sonrası Türkçe telaffuzu içermiyor; Piper sesleri için son uygun sürüm.
	release = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/"
	voices  = "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/"
)

func voice(name, sum string, size int64) helpers.Item {
	return helpers.Item{ID: "voice-" + name, Kind: "voice", Files: []helpers.File{{URL: voices + "vits-piper-tr_TR-" + name + "-medium.tar.bz2", SHA256: sum, Size: size, Archive: true}}}
}

var Catalog = []helpers.Item{
	{ID: program, Kind: "voice-program", Files: []helpers.File{{URL: release + "sherpa-onnx-v1.13.8-win-x64-shared-MT-Release.tar.bz2", SHA256: "6dffdc715a4465b989446a6105265d2cb345e7101591a17d35534b6758f6e8df", Size: 24805859, Archive: true}}},
	voice("fettah", "314a9910616fb17be882c77f0bcf76796a1914d4d606f3c984f9094cb9abf1e5", 67174342),
	voice("fahrettin", "2ee3c18b5dc0a5faf913f995b027163befa6e7a6ad2f5c6b8a2e99fe1aad8b6d", 67212827),
	voice("dfki", "b63babaefcdd63202c7079aba25b72a2013825ad5895e2aeff03d1ae5a5b3bbf", 67201221),
}

type Settings struct {
	Voice string  `json:"voice"`
	Speed float64 `json:"speed"`
}

type Service struct {
	store   *store.Store
	install *helpers.Installer
	turn    chan struct{} // aynı anda tek seslendirme
	command func(ctx context.Context, name string, args ...string) *exec.Cmd
}

func New(st *store.Store, in *helpers.Installer) *Service {
	return &Service{store: st, install: in, turn: make(chan struct{}, 1), command: exec.CommandContext}
}

func (s *Service) isVoice(id string) bool {
	for _, it := range s.install.Items() {
		if it.ID == id && it.Kind == "voice" {
			return s.install.Installed(id)
		}
	}
	return false
}

// Settings seçili ses kurulu değilse kurulu olan ilk sesi, hiçbiri yoksa boş ses döner.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	out := Settings{Speed: 1}
	raw, err := s.store.Setting(ctx, settingsKey)
	if err != nil {
		return out, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			return out, err
		}
	}
	if s.isVoice(out.Voice) {
		return out, nil
	}
	out.Voice = ""
	for _, it := range s.install.Items() {
		if out.Voice == "" && s.isVoice(it.ID) {
			out.Voice = it.ID
		}
	}
	return out, nil
}

func (s *Service) Ready(ctx context.Context) bool {
	set, err := s.Settings(ctx)
	return err == nil && set.Voice != "" && s.install.Installed(program)
}

func (s *Service) Set(ctx context.Context, v Settings) error {
	if !s.isVoice(v.Voice) {
		return ErrNotInstalled
	}
	if v.Speed < 0.5 || v.Speed > 2 {
		return ErrSettings
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.store.SetSetting(ctx, settingsKey, string(raw))
}

// Speak tek bir cümleyi WAV olarak döner.
func (s *Service) Speak(ctx context.Context, sentence string) ([]byte, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	exe, err := s.install.Find(program, "sherpa-onnx-offline-tts.exe")
	if err != nil || set.Voice == "" {
		return nil, ErrNotInstalled
	}
	tokens, err := s.install.Find(set.Voice, "tokens.txt")
	if err != nil {
		return nil, ErrNotInstalled
	}
	folder := filepath.Dir(tokens)
	model, err := filepath.Glob(filepath.Join(escapeGlob(folder), "*.onnx"))
	if err != nil || len(model) == 0 {
		return nil, ErrNotInstalled
	}
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	tmp, err := os.MkdirTemp("", "hub-ses-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "ses.wav")
	args := []string{
		"--vits-model=" + model[0], "--vits-tokens=" + tokens, "--vits-data-dir=" + filepath.Join(folder, "espeak-ng-data"),
		"--num-threads=4", "--speed=" + strconv.FormatFloat(set.Speed, 'f', -1, 64), "--output-filename=" + out, "--", sentence,
	}
	for i := range args {
		if args[i], err = ansi(args[i]); err != nil {
			return nil, err
		}
	}
	limited, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := s.command(limited, exe, args...)
	// Kitaplıkları paketine göre bin ya da lib klasöründedir.
	cmd.Env = append(os.Environ(), "PATH="+filepath.Join(filepath.Dir(exe), "..", "lib")+string(os.PathListSeparator)+os.Getenv("PATH"))
	said, err := helpers.Run(cmd)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	wav, readErr := os.ReadFile(out)
	if err != nil || readErr != nil {
		slog.Error("seslendirme başarısız", "hata", err, "çıktı", tail(said))
		return nil, fmt.Errorf("%w: %v", ErrFailed, errors.Join(err, readErr))
	}
	return wav, nil
}

func tail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 500 {
		s = s[len(s)-500:]
	}
	return strings.ToValidUTF8(s, "?")
}

// escapeGlob klasör adındaki köşeli parantez gibi işaretleri desen olmaktan çıkarır.
func escapeGlob(path string) string { return strings.ReplaceAll(path, "[", "[[]") }
