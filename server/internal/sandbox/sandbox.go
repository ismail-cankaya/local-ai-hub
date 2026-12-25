// Package sandbox modelin yazdığı Python'u açık bir ekrandaki kapalı çerçevede çalıştırtır (ADR-0030).
package sandbox

import (
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

// Frame kodun çalıştığı sayfadır; CSP ona hiçbir bağlantı bırakmaz.
//
//go:embed frame.html
var Frame string

const CSP = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' blob:; worker-src blob:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

const (
	maxInput  = 40 << 20
	maxInputs = 20
	maxFile   = 8 << 20
	maxFiles  = 5
	maxOutput = 20_000 // karakter
	runLimit  = 2 * time.Minute
)

var (
	ErrTaken    = errors.New("iş başka bir ekranda çalışıyor ya da bitti")
	errNoScreen = errors.New("Python için uygulamanın bilgisayarda ya da tarayıcıda açık ve görünür olması gerekiyor; açık ekran bulunamadı")
	errLimit    = errors.New("ekran sonucu göndermedi")
)

type File struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// Job ekranın çalıştıracağı iştir.
type Job struct {
	Code     string   `json:"code"`
	Files    []File   `json:"files"`
	Packages []string `json:"packages"` // kuruluysa ek paket dosyaları
}

// Outcome ekranın gönderdiği sonuçtur.
type Outcome struct {
	Output, Error string
	Files         []File
}

type Service struct {
	store      *store.Store
	installer  *helpers.Installer
	screenWait time.Duration

	mu       sync.Mutex
	jobs     map[string]*job
	watchers map[chan struct{}]bool
}

type job struct {
	Job
	userID  string
	taken   chan struct{} // bir ekran işi alınca kapanır
	claimed bool
	done    chan Outcome
}

func New(s *store.Store, in *helpers.Installer) *Service {
	return &Service{store: s, installer: in, screenWait: 30 * time.Second, jobs: map[string]*job{}, watchers: map[chan struct{}]bool{}}
}

// Watch yeni iş gelince uyandırır.
func (s *Service) Watch() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.watchers[ch] = true
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.watchers, ch)
		s.mu.Unlock()
	}
}

// Waiting henüz hiçbir ekranın almadığı işlerdir.
func (s *Service) Waiting(userID string) (ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, j := range s.jobs {
		if j.userID == userID && !j.claimed {
			ids = append(ids, id)
		}
	}
	return ids
}

// Claim işi tek bir ekrana verir.
func (s *Service) Claim(userID, id string) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.userID != userID || j.claimed {
		return Job{}, ErrTaken
	}
	j.claimed = true
	close(j.taken)
	return j.Job, nil
}

func (s *Service) Finish(userID, id string, out Outcome) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.userID != userID || !j.claimed {
		return ErrTaken
	}
	delete(s.jobs, id)
	j.done <- out
	return nil
}

func (s *Service) run(ctx context.Context, userID string, in Job) (Outcome, error) {
	id := rand.Text()
	j := &job{Job: in, userID: userID, taken: make(chan struct{}), done: make(chan Outcome, 1)}
	s.mu.Lock()
	s.jobs[id] = j
	for w := range s.watchers {
		select {
		case w <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.jobs, id)
		s.mu.Unlock()
	}()
	screen := time.NewTimer(s.screenWait)
	defer screen.Stop()
	select {
	case <-j.taken:
	case <-screen.C:
		return Outcome{}, errNoScreen
	case <-ctx.Done():
		return Outcome{}, ctx.Err()
	}
	select {
	case out := <-j.done:
		return out, nil
	case <-ctx.Done():
		return Outcome{}, errLimit
	}
}

func (s *Service) packages() []string {
	if s.installer != nil && s.installer.Installed(Packages) {
		return Wheels()
	}
	return []string{}
}

// Tool modelin çağıracağı araçtır. Private: dosyaları kendiliğinden alır, çıktısı onlardan parça taşıyabilir.
func (s *Service) Tool() tools.Tool {
	return tools.Tool{Name: "run_python", Level: tools.Execute, Private: true, Timeout: runLimit,
		Parameters: []byte(`{"type":"object","properties":{"code":{"type":"string","description":"Çalıştırılacak Python kodu; sonucu print ile yaz"}},"required":["code"]}`),
		Describe: func(ctx context.Context, c tools.Call) string {
			text := "Kapalı bir ortamda Python çalıştırır; hesap, tablo çözümleme ve grafik içindir. İnternet ve bilgisayarın dosyaları yoktur. Her çalıştırma sıfırdan başlar ve en çok 30 saniye sürer. " +
				"Bulunduğu klasöre kaydettiğin dosyalar kullanıcıya gösterilir. "
			if len(s.packages()) > 0 {
				text += "pandas, numpy, matplotlib ve openpyxl var; açık matplotlib grafikleri kendiliğinden gösterilir."
			} else {
				text += "Yalnızca standart kütüphane var: pandas ve matplotlib yok; tabloyu csv ile oku, grafiği SVG dosyası olarak yaz."
			}
			if names, err := s.inputs(ctx, c, nil); err == nil && len(names) > 0 {
				text += " Klasördeki dosyalar: " + strings.Join(names, ", ")
			}
			return text
		},
		Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
			var in struct{ Code string }
			if err := tools.Decode(c.Args, &in); err != nil {
				return tools.Result{}, err
			}
			if strings.TrimSpace(in.Code) == "" {
				return tools.Result{}, errors.New("kod boş")
			}
			job := Job{Code: in.Code, Files: []File{}, Packages: s.packages()}
			if _, err := s.inputs(ctx, c, &job.Files); err != nil {
				return tools.Result{}, err
			}
			out, err := s.run(ctx, c.UserID, job)
			if err != nil {
				return tools.Result{}, err
			}
			return result(out)
		}}
}

func result(out Outcome) (res tools.Result, err error) {
	if out.Error != "" {
		return res, errors.New(strings.TrimSpace(tail(out.Error, 3000) + "\n" + clip(out.Output, 1000)))
	}
	res.Text = clip(out.Output, maxOutput)
	var names []string
	for _, f := range out.Files[:min(len(out.Files), maxFiles)] {
		if len(f.Data) == 0 || len(f.Data) > maxFile {
			continue
		}
		name := strings.Join(strings.Fields(filepath.Base(filepath.ToSlash(f.Name))), " ")
		res.Files = append(res.Files, store.CallFile{Name: name, Mime: mimeOf(name, f.Data), Data: f.Data})
		names = append(names, name)
	}
	if len(names) > 0 {
		res.Text += "\nOluşan dosyalar (kullanıcı görüyor): " + strings.Join(names, ", ")
	}
	if strings.TrimSpace(res.Text) == "" {
		res.Text = "Kod çalıştı ama hiçbir şey yazmadı."
	}
	return res, nil
}

// mimeOf yalnızca resimleri tanır; gerisi indirilecek dosyadır.
func mimeOf(name string, data []byte) string {
	if strings.EqualFold(filepath.Ext(name), ".svg") {
		return "image/svg+xml"
	}
	if m := http.DetectContentType(data); slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, m) {
		return m
	}
	return "application/octet-stream"
}

// inputs sohbete eklenen ve havuzlarındaki tabloların adlarını, istenirse içeriklerini verir.
func (s *Service) inputs(ctx context.Context, c tools.Call, out *[]File) (names []string, err error) {
	files, err := s.store.ChatFiles(ctx, c.UserID, c.ChatID)
	if err != nil {
		return nil, err
	}
	pools, err := s.store.ChatPools(ctx, c.UserID, c.ChatID)
	if err != nil {
		return nil, err
	}
	for _, id := range pools.All() {
		items, err := s.store.ListItems(ctx, c.UserID, id)
		if err != nil {
			return nil, err
		}
		for _, i := range items {
			if i.FileID != "" && documents.Tabular(i.Name) {
				files = append(files, store.File{ID: i.FileID, Name: i.Name, Size: i.Size})
			}
		}
	}
	seen, total := map[string]bool{}, int64(0)
	for _, f := range files {
		if len(seen) == maxInputs || seen[f.Name] || total+f.Size > maxInput {
			continue
		}
		seen[f.Name] = true
		total += f.Size
		if out == nil {
			names = append(names, f.Name)
			continue
		}
		list, err := s.content(ctx, c.UserID, f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		*out = append(*out, list...)
	}
	return names, nil
}

func (s *Service) content(ctx context.Context, userID string, f store.File) (out []File, err error) {
	data, err := s.store.FileData(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	if data != nil {
		tables, err := documents.Tables(f.Name, data)
		for _, t := range tables {
			out = append(out, File(t))
		}
		return out, err
	}
	_, parts, err := s.store.ReadFile(ctx, userID, f.ID)
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text + "\n")
	}
	name := f.Name
	if ext := strings.ToLower(filepath.Ext(name)); !slices.Contains([]string{".txt", ".md", ".csv", ".tsv", ".json", ".xml", ".log"}, ext) {
		name += ".txt"
	}
	return []File{{name, []byte(b.String())}}, err
}

func clip(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}

// tail hatanın sonunu tutar; Python asıl sebebi en sona yazar.
func tail(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return "…" + string(r[len(r)-n:])
	}
	return text
}
