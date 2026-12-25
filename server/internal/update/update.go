package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxManifest = 64 << 10
	maxFile     = 1 << 30
)

var (
	ErrOff     = errors.New("bu program güncelleme anahtarı olmadan derlenmiş")
	ErrNone    = errors.New("yayımlanmış sürüm yok")
	ErrNothing = errors.New("kurulacak yeni sürüm yok")
	ErrBusy    = errors.New("güncelleme sürüyor")
	ErrSource  = errors.New("güncelleme sayfasına ulaşılamadı")
)

// Güncellemenin aşamaları.
const (
	PhaseIdle        = ""
	PhaseDownloading = "downloading"
	PhaseWaiting     = "waiting" // süren cevabın bitmesi bekleniyor
	PhaseSwitching   = "switching"
)

type State struct {
	Version   string   `json:"version"`
	Enabled   bool     `json:"enabled"`
	Latest    string   `json:"latest,omitempty"` // yeni ve denenebilir sürüm
	Checked   bool     `json:"checked"`
	Phase     string   `json:"phase"`
	Done      int64    `json:"done"`
	Total     int64    `json:"total"`
	ErrorCode string   `json:"errorCode,omitempty"`
	Failed    *Failure `json:"failed,omitempty"`
}

type Updater struct {
	dir     *Dir
	version string
	source  string
	key     ed25519.PublicKey
	http    *http.Client
	busy    func() bool // süren iş varken sürüm değişmez
	change  func()      // servisi kapatıp başlatıcıya döner
	base    context.Context
	stop    context.CancelFunc
	work    sync.WaitGroup

	mu      sync.Mutex
	state   State
	release Release
}

// NewUpdater key boş ya da sürüm "dev" ise güncelleme kapalıdır.
func NewUpdater(dir *Dir, version, source, key string, busy func() bool, change func()) *Updater {
	base, stop := context.WithCancel(context.Background())
	raw, _ := base64.StdEncoding.DecodeString(key)
	_, known := parse(version)
	return &Updater{dir: dir, version: version, source: strings.TrimRight(source, "/"), key: raw, busy: busy, change: change, base: base, stop: stop,
		state: State{Version: version, Enabled: known && len(raw) == ed25519.PublicKeySize},
		http: &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 || r.URL.Scheme != "https" && !local(r.URL) {
				return errors.New("güncelleme sayfası güvensiz bir adrese yönlendirdi")
			}
			return nil
		}}}
}

func local(u *url.URL) bool { return u.Hostname() == "127.0.0.1" }

func (u *Updater) Shutdown() {
	u.stop()
	u.work.Wait()
}

func (u *Updater) State() State {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := u.state
	if s, err := u.dir.read(); err == nil {
		out.Failed = s.Failed
	}
	return out
}

func (u *Updater) set(edit func(*State)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	edit(&u.state)
}

func (u *Updater) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.source+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "local-ai-hub")
	resp, err := u.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSource, err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNone
	}
	return nil, fmt.Errorf("%w: %s", ErrSource, resp.Status)
}

// Check yayımlanan son sürümü sorar.
func (u *Updater) Check(ctx context.Context) error {
	if !u.State().Enabled {
		return ErrOff
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	resp, err := u.get(ctx, "/latest/download/"+Manifest)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxManifest))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSource, err)
	}
	r, err := Open(raw, u.key)
	if err != nil {
		return err
	}
	s, err := u.dir.read()
	if err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.release, u.state.Checked, u.state.Latest, u.state.ErrorCode = r, true, "", ""
	if Newer(r.Version, u.version) && !slices.Contains(s.Bad, r.Version) {
		u.state.Latest = r.Version
	}
	return nil
}

// Install son denetimde bulunan sürümü indirir; süren iş bitince ona geçilir.
func (u *Updater) Install() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case !u.state.Enabled:
		return ErrOff
	case u.state.Phase != PhaseIdle:
		return ErrBusy
	case u.state.Latest == "":
		return ErrNothing
	}
	r := u.release
	u.state.Phase, u.state.ErrorCode, u.state.Done, u.state.Total = PhaseDownloading, "", 0, 0
	for _, name := range []string{ServiceFile, AppFile} {
		u.state.Total += r.Files[name].Size
	}
	u.work.Go(func() {
		err := u.install(u.base, r)
		if err == nil || u.base.Err() != nil {
			return
		}
		slog.Error("güncelleme kurulamadı", "sürüm", r.Version, "hata", err)
		u.set(func(s *State) { s.Phase, s.ErrorCode = PhaseIdle, Code(err) })
	})
	return nil
}

func (u *Updater) install(ctx context.Context, r Release) error {
	if err := os.MkdirAll(filepath.Join(u.dir.path, r.Version), 0o700); err != nil {
		return err
	}
	for _, name := range []string{ServiceFile, AppFile} {
		if f, ok := r.Files[name]; ok {
			if err := u.download(ctx, r.Version, name, f); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	u.set(func(s *State) { s.Phase = PhaseWaiting })
	for u.busy() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if err := u.dir.change(func(s *state) {
		if s.Hashes == nil {
			s.Hashes = map[string]string{}
		}
		s.Hashes[r.Version], s.Trial, s.Attempts, s.Failed = r.Files[ServiceFile].SHA256, r.Version, 0, nil
	}); err != nil {
		return err
	}
	u.set(func(s *State) { s.Phase = PhaseSwitching })
	u.change()
	return nil
}

// download dosyayı indirir; boyutu ya da özeti tutmazsa siler.
func (u *Updater) download(ctx context.Context, version, name string, f File) error {
	target := u.dir.file(version, name)
	if sum, err := hashOf(target); err == nil && sum == f.SHA256 {
		u.set(func(s *State) { s.Done += f.Size })
		return nil
	}
	if f.Size <= 0 || f.Size > maxFile {
		return errors.New("dosya boyutu geçersiz")
	}
	resp, err := u.get(ctx, "/download/v"+version+"/"+name)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	out, err := os.OpenFile(target+".part", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h, progress(func(n int) { u.set(func(s *State) { s.Done += int64(n) }) })), io.LimitReader(resp.Body, f.Size+1))
	if err != nil {
		err = fmt.Errorf("%w: %v", ErrSource, err)
	}
	err = errors.Join(err, out.Sync(), out.Close())
	if err == nil && (n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256) {
		err = ErrSignature
	}
	if err != nil {
		return errors.Join(err, os.Remove(target+".part"))
	}
	return os.Rename(target+".part", target)
}

type progress func(n int)

func (p progress) Write(b []byte) (int, error) { p(len(b)); return len(b), nil }

// App çalışan sürümle gelen Android uygulamasıdır; yoksa boş döner.
func (u *Updater) App() (path, version string, size int64) {
	path = u.dir.file(u.version, AppFile)
	info, err := os.Stat(path)
	if err != nil {
		return "", "", 0
	}
	return path, u.version, info.Size()
}

// Code hatanın arayüzdeki karşılığıdır.
func Code(err error) string {
	switch {
	case errors.Is(err, ErrOff):
		return "update_off"
	case errors.Is(err, ErrNone):
		return "update_none"
	case errors.Is(err, ErrNothing):
		return "update_nothing"
	case errors.Is(err, ErrBusy):
		return "update_busy"
	case errors.Is(err, ErrSignature):
		return "update_signature"
	case errors.Is(err, ErrSource):
		return "update_source"
	}
	return "internal"
}
