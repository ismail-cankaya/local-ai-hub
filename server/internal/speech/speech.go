// Package speech konuşmayı yazıya döker (ADR-0024). İşlemcide çalışır, ekran kartını sohbete bırakır.
package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var (
	ErrNotInstalled = errors.New("yazıya dökme programı ya da modeli kurulu değil")
	ErrAudio        = errors.New("ses okunamadı")
	ErrFailed       = errors.New("ses yazıya dökülemedi")
	ErrNoRecordings = errors.New("ölçüm için kayıt yok")
)

const (
	program     = "whisper"
	settingsKey = "speech_model"
	idle        = 5 * time.Minute

	MaxBytes = 120 << 20 // 16 kHz tek kanalda yaklaşık bir saat
)

const (
	whisperRelease = "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/"
	whisperModels  = "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/"
)

func model(id, file, sum string, size int64) helpers.Item {
	return helpers.Item{ID: id, Kind: "speech-model", Files: []helpers.File{{Name: "model.bin", URL: whisperModels + file, SHA256: sum, Size: size}}}
}

// Catalog kurulabilecek program ve modellerdir; ilk kurulu model seçim yapılmadıysa kullanılır.
var Catalog = []helpers.Item{
	{ID: program, Kind: "speech-program", Files: []helpers.File{{URL: whisperRelease + "whisper-bin-x64.zip", SHA256: "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b", Size: 9168428, Archive: true}}},
	model("whisper-turbo", "ggml-large-v3-turbo-q5_0.bin", "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2", 574041195),
	model("whisper-medium", "ggml-medium-q5_0.bin", "19fea4b380c3a618ec4723c3eef2eb785ffba0d0538cf43f8f235e7b3b34220f", 539212467),
	model("whisper-small", "ggml-small-q5_1.bin", "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb", 190085487),
}

type Service struct {
	store   *store.Store
	install *helpers.Installer
	server  *helpers.Server
	dir     string // ölçüm kayıtları
	command func(name string, args ...string) *exec.Cmd
}

func New(st *store.Store, in *helpers.Installer, dir string) *Service {
	return &Service{store: st, install: in, server: helpers.NewServer(idle), dir: dir, command: exec.Command}
}

func (s *Service) Shutdown() { s.server.Stop() }

func (s *Service) isModel(id string) bool {
	for _, it := range s.install.Items() {
		if it.ID == id && it.Kind == "speech-model" {
			return s.install.Installed(id)
		}
	}
	return false
}

// Model kullanılacak modeldir; hiçbiri kurulu değilse boştur.
func (s *Service) Model(ctx context.Context) (string, error) {
	id, err := s.store.Setting(ctx, settingsKey)
	if err != nil {
		return "", err
	}
	if s.isModel(id) {
		return id, nil
	}
	for _, it := range s.install.Items() {
		if s.isModel(it.ID) {
			return it.ID, nil
		}
	}
	return "", nil
}

func (s *Service) Ready(ctx context.Context) bool {
	id, err := s.Model(ctx)
	return err == nil && id != "" && s.install.Installed(program)
}

func (s *Service) Select(ctx context.Context, id string) error {
	if !s.isModel(id) {
		return ErrNotInstalled
	}
	return s.store.SetSetting(ctx, settingsKey, id)
}

func (s *Service) Transcribe(ctx context.Context, wav []byte) (string, error) {
	id, err := s.Model(ctx)
	if err != nil {
		return "", err
	}
	return s.transcribe(ctx, id, wav)
}

func (s *Service) transcribe(ctx context.Context, id string, wav []byte) (string, error) {
	if _, err := duration(wav); err != nil {
		return "", err
	}
	if !s.isModel(id) || !s.install.Installed(program) {
		return "", ErrNotInstalled
	}
	exe, err := s.install.Find(program, "whisper-server.exe")
	if err != nil {
		return "", ErrNotInstalled
	}
	path, err := s.install.Find(id, "model.bin")
	if err != nil {
		return "", ErrNotInstalled
	}
	var text string
	err = s.server.Use(ctx, id, func(port, prefix string) *exec.Cmd {
		threads := strconv.Itoa(min(8, max(2, runtime.NumCPU()/2)))
		return s.command(exe, "-m", path, "-l", "tr", "-t", threads, "-sns", "--host", "127.0.0.1", "--port", port, "--request-path", prefix)
	}, func(base string) error {
		text, err = infer(ctx, base, wav)
		return err
	})
	return text, err
}

func infer(ctx context.Context, base string, wav []byte) (string, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "ses.wav")
	if err != nil {
		return "", err
	}
	_, _ = part.Write(wav)
	_ = form.WriteField("response_format", "json")
	_ = form.WriteField("temperature", "0")
	if err := form.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/inference", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var out struct{ Text *string }
	if err != nil || resp.StatusCode != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.Text == nil {
		return "", fmt.Errorf("%w: %s", ErrFailed, resp.Status)
	}
	return clean(*out.Text), nil
}

var (
	// Modelin ses yokken yazdığı işaretler ve eğitim altyazılarından kalan cümleler.
	marks    = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|[♪♫]+|\*[^*]*\*`)
	invented = regexp.MustCompile(`(?i)^(alt ?yazı([ :.].*)?|[iİ]zlediğiniz için teşekkür.*|abone ol.*|bir sonraki videoda görüşmek üzere\.?)$`)
)

func clean(text string) string {
	text = strings.Join(strings.Fields(marks.ReplaceAllString(text, " ")), " ")
	if invented.MatchString(text) || strings.Trim(text, " .,!?…-") == "" {
		return ""
	}
	return text
}

// duration WAV dosyasını denetler ve süresini saniye olarak döner.
func duration(wav []byte) (float64, error) {
	if len(wav) < 44 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0, ErrAudio
	}
	var rate uint32
	for at := 12; at+8 <= len(wav); {
		size := int(binary.LittleEndian.Uint32(wav[at+4:]))
		switch string(wav[at : at+4]) {
		case "fmt ":
			if at+20 > len(wav) {
				return 0, ErrAudio
			}
			rate = binary.LittleEndian.Uint32(wav[at+16:])
		case "data":
			if size = min(size, len(wav)-at-8); rate == 0 || size == 0 {
				return 0, ErrAudio
			}
			return float64(size) / float64(rate), nil
		}
		at += 8 + size + size%2
	}
	return 0, ErrAudio
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
