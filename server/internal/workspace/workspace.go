// Package workspace modelin bir proje klasörünün kopyasında çalışmasını sağlar (ADR-0034).
package workspace

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const maxCommand = 2000

var (
	ErrInput = errors.New("çalışma alanı bilgisi geçersiz")
	ErrBusy  = errors.New("çalışma alanında bir komut sürüyor")
	ErrNoEnv = errors.New("kapalı çalışma ortamı kurulu değil")
)

// Runner komutu kapalı ortamda çalıştırır. files ortama kopyalanır; ağ kapalıyken değişen dosyalar back'e verilir.
type Runner interface {
	Ready() bool
	Run(ctx context.Context, id, command string, files *os.Root, network bool, back func(name string, data []byte) error) (Outcome, error)
}

type Outcome struct {
	Output string `json:"output"` // sonu
	Code   int    `json:"code"`   // 0 başarılı
}

// Setup hazırlık komutunun durumudur.
type Setup struct {
	Status string `json:"status"` // "", running, done, failed
	Output string `json:"output,omitempty"`
}

type State struct {
	store.Workspace
	Changes []Change `json:"changes"`
	SetupAt Setup    `json:"setupState"`
	News
}

type Service struct {
	store *store.Store
	dir   string
	env   Runner

	mu     sync.Mutex
	locks  map[string]*sync.Mutex
	setups map[string]Setup
	ctx    context.Context
	stop   context.CancelFunc
	wg     sync.WaitGroup
}

func New(s *store.Store, dir string, env Runner) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{store: s, dir: dir, env: env, locks: map[string]*sync.Mutex{}, setups: map[string]Setup{}, ctx: ctx, stop: stop}
}

func (s *Service) Shutdown() { s.stop(); s.wg.Wait() }

// lock aynı alandaki dosya işlerini sıraya sokar.
func (s *Service) lock(id string) func() {
	s.mu.Lock()
	l := s.locks[id]
	if l == nil {
		l = &sync.Mutex{}
		s.locks[id] = l
	}
	s.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func (s *Service) open(id, which string) (*os.Root, error) {
	return os.OpenRoot(filepath.Join(s.dir, id, which))
}

// both ilk hâli ve çalışılan kopyayı açar.
func (s *Service) both(id string) (base, work *os.Root, done func(), err error) {
	if base, err = s.open(id, "base"); err != nil {
		return nil, nil, nil, err
	}
	if work, err = s.open(id, "work"); err != nil {
		base.Close()
		return nil, nil, nil, err
	}
	return base, work, func() { base.Close(); work.Close() }, nil
}

// Create klasörü kopyalar ve üzerinde çalışılacak sohbeti açar.
func (s *Service) Create(ctx context.Context, w store.Workspace, model string) (store.Workspace, error) {
	if len(w.Setup) > maxCommand || len(w.Test) > maxCommand {
		return w, ErrInput
	}
	if err := knowledge.CheckFolder(w.Folder); err != nil {
		return w, err
	}
	w.Folder = filepath.Clean(w.Folder)
	if rel, err := filepath.Rel(w.Folder, s.dir); err == nil && filepath.IsLocal(rel) {
		return w, knowledge.ErrFolderTooBroad // kendi kopyasını kopyalamasın
	}
	from, err := os.OpenRoot(w.Folder)
	if err != nil {
		return w, knowledge.ErrFolderMissing
	}
	defer from.Close()
	names, left, err := list(from)
	if err != nil {
		return w, err
	}
	w.ID, w.Skipped = rand.Text(), left
	home := filepath.Join(s.dir, w.ID)
	if err := s.fill(ctx, from, home, names); err != nil {
		return w, errors.Join(err, os.RemoveAll(home))
	}
	chat, err := s.store.CreateChatWith(ctx, w.UserID, store.NewChat{Model: model, Title: cmp.Or(strings.TrimSpace(w.Title), filepath.Base(w.Folder))})
	if err != nil {
		return w, errors.Join(err, os.RemoveAll(home))
	}
	w.ChatID, w.Title = chat.ID, chat.Title
	return s.store.AddWorkspace(ctx, w)
}

func (s *Service) fill(ctx context.Context, from *os.Root, home string, names []string) error {
	for _, which := range []string{"base", "work"} {
		if err := os.MkdirAll(filepath.Join(home, which), 0o700); err != nil {
			return err
		}
	}
	base, work, done, err := s.both(filepath.Base(home))
	if err != nil {
		return err
	}
	defer done()
	for _, name := range names {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := copyFile(from, base, name); err != nil {
			return err
		}
		if err := copyFile(base, work, name); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) State(ctx context.Context, userID, id string) (out State, err error) {
	if out.Workspace, err = s.store.Workspace(ctx, userID, id); err != nil {
		return out, err
	}
	defer s.lock(id)()
	base, work, done, err := s.both(id)
	if err != nil {
		return out, err
	}
	defer done()
	s.mu.Lock()
	out.SetupAt = s.setups[id]
	s.mu.Unlock()
	if real, err := os.OpenRoot(out.Folder); err == nil { // klasör taşınmışsa çalışma yine açılır
		defer real.Close()
		if out.News, err = news(real, base, work, nil); err != nil {
			slog.Warn("asıl klasör karşılaştırılamadı", "alan", id, "hata", err)
			out.News = News{}
		}
	}
	out.Changes, err = changes(base, work)
	return out, err
}

// Pick onaylanan dosyadır; Hash kullanıcının gördüğü önerinin özetidir.
type Pick struct{ Path, Hash string }

// Apply onaylanan dosyaları asıl klasöre yazar. Biri bile değişmişse hiçbirini yazmaz.
func (s *Service) Apply(ctx context.Context, userID, id string, picks []Pick) error {
	w, err := s.store.Workspace(ctx, userID, id)
	if err != nil {
		return err
	}
	if len(picks) == 0 {
		return ErrInput
	}
	defer s.lock(id)()
	base, work, done, err := s.both(id)
	if err != nil {
		return err
	}
	defer done()
	real, err := os.OpenRoot(w.Folder)
	if err != nil {
		return knowledge.ErrFolderMissing
	}
	defer real.Close()
	type write struct {
		name          string
		before, after []byte
	}
	var writes []write
	for _, p := range picks {
		name, err := clean(p.Path)
		if err != nil {
			return err
		}
		before, err := read(base, name)
		if err != nil {
			return err
		}
		after, err := read(work, name)
		if err != nil {
			return err
		}
		now, err := read(real, name)
		if err != nil || digest(after) != p.Hash || (now == nil) != (before == nil) || digest(now) != digest(before) {
			return errors.Join(ErrConflict, err)
		}
		writes = append(writes, write{name, before, after})
	}
	undo := filepath.Join(s.dir, id, "undo", strconv.FormatInt(time.Now().UnixMilli(), 10))
	if err := os.MkdirAll(undo, 0o700); err != nil {
		return err
	}
	saved, err := os.OpenRoot(undo)
	if err != nil {
		return err
	}
	defer saved.Close()
	for _, x := range writes {
		if x.before != nil {
			if err := put(saved, x.name, x.before); err != nil {
				return err
			}
		}
	}
	for i, x := range writes {
		if err := set(real, x.name, x.after); err != nil {
			for _, y := range writes[:i+1] { // yarım uygulanmış bir değişiklik kalmasın
				err = errors.Join(err, set(real, y.name, y.before))
			}
			return err
		}
	}
	for _, x := range writes {
		if err := set(base, x.name, x.after); err != nil {
			return err
		}
	}
	return nil
}

// set dosyayı yazar; içerik nil ise siler.
func set(root *os.Root, name string, data []byte) error {
	if data == nil {
		if err := root.Remove(name); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return put(root, name, data)
}

// Discard seçilen önerileri, hiç seçilmediyse hepsini atar; asıl klasöre dokunmaz.
func (s *Service) Discard(ctx context.Context, userID, id string, names []string) error {
	if _, err := s.store.Workspace(ctx, userID, id); err != nil {
		return err
	}
	defer s.lock(id)()
	base, work, done, err := s.both(id)
	if err != nil {
		return err
	}
	defer done()
	list, err := changes(base, work)
	if err != nil {
		return err
	}
	for _, c := range list {
		if len(names) > 0 && !slices.Contains(names, c.Path) {
			continue
		}
		before, err := read(base, c.Path)
		if err != nil {
			return err
		}
		if err := set(work, c.Path, before); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SetCommands(ctx context.Context, userID, id, setup, test string) error {
	if len(setup) > maxCommand || len(test) > maxCommand {
		return ErrInput
	}
	return s.store.SetWorkspaceCommands(ctx, userID, id, strings.TrimSpace(setup), strings.TrimSpace(test))
}

// Prepare hazırlık komutunu ağı açık olarak, modelin dokunmadığı ilk kopyada başlatır.
func (s *Service) Prepare(ctx context.Context, userID, id string) error {
	w, err := s.store.Workspace(ctx, userID, id)
	if err != nil {
		return err
	}
	if w.Setup == "" {
		return ErrInput
	}
	if !s.env.Ready() {
		return ErrNoEnv
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setups[id].Status == "running" {
		return ErrBusy
	}
	s.setups[id] = Setup{Status: "running"}
	s.wg.Go(func() {
		state := Setup{Status: "failed"}
		base, err := s.open(id, "base")
		if err == nil {
			var out Outcome
			out, err = s.env.Run(s.ctx, id, w.Setup, base, true, nil)
			base.Close()
			state.Output = out.Output
			if err == nil && out.Code == 0 {
				state.Status = "done"
			}
		}
		if err != nil {
			slog.Error("hazırlık komutu çalışmadı", "alan", id, "hata", err)
		}
		s.mu.Lock()
		s.setups[id] = state
		s.mu.Unlock()
	})
	return nil
}

// test kullanıcının test komutunu modelin kopyasında, ağ kapalı çalıştırır ve ürettiği dosyaları kopyaya alır.
func (s *Service) test(ctx context.Context, w store.Workspace) (Outcome, error) {
	defer s.lock(w.ID)()
	work, err := s.open(w.ID, "work")
	if err != nil {
		return Outcome{}, err
	}
	defer work.Close()
	return s.env.Run(ctx, w.ID, w.Test, work, false, func(name string, data []byte) error {
		name, err := clean(name)
		if err != nil {
			return nil // ortamdaki geçici ya da gizli dosya alınmaz
		}
		return set(work, name, data)
	})
}

// Prune sohbeti kalıcı silinmiş alanların kopyalarını siler.
func (s *Service) Prune(ctx context.Context) error {
	keep, err := s.store.WorkspaceIDs(ctx)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		if e.IsDir() && len(e.Name()) == len(rand.Text()) && !slices.Contains(keep, e.Name()) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(s.dir, e.Name())))
		}
	}
	return err
}
