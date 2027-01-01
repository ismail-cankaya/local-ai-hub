// Package schedule görevleri zamanı ya da dosyası gelince başlatır (ADR-0032).
package schedule

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	interval = 30 * time.Second
	allDays  = 1<<7 - 1
)

var ErrInput = errors.New("zamanlama geçersiz")

type Service struct {
	store *store.Store
	jobs  *jobs.Manager
	now   func() time.Time

	mu      sync.Mutex                       // aynı anda tek bakış
	pending map[string]map[string]store.Item // önceki bakışta görülen, henüz oturmamış dosyalar
}

func New(s *store.Store, j *jobs.Manager) *Service {
	return &Service{store: s, jobs: j, now: time.Now, pending: map[string]map[string]store.Item{}}
}

// Run ctx bitene kadar zamanı gelenleri başlatır.
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		s.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) Add(ctx context.Context, x store.Schedule) (store.Schedule, error) {
	x, seen, err := s.prepare(x)
	if err != nil {
		return x, err
	}
	return s.store.AddSchedule(ctx, x, seen)
}

// Edit kurulu görevi değiştirir; kapalıysa kapalı kalır. Çalışıp bitmiş tek seferlik görev yeni zamanıyla yeniden açılır.
func (s *Service) Edit(ctx context.Context, x store.Schedule) (store.Schedule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.store.Schedule(ctx, x.UserID, x.ID)
	if err != nil {
		return x, err
	}
	x, seen, err := s.prepare(x)
	if err != nil {
		return x, err
	}
	if old.Kind == store.OnFile && x.Kind == store.OnFile && filepath.Clean(old.Folder) == filepath.Clean(x.Folder) {
		seen = nil // bu arada gelen dosya atlanmasın
	} else {
		delete(s.pending, x.ID)
	}
	x.Enabled, x.LastChat = old.Enabled || old.Kind == store.Once && old.NextAt == 0, old.LastChat
	return x, s.store.EditSchedule(ctx, x, seen)
}

// prepare bilgiyi denetler, sıradaki anı ve klasörde şu an duran dosyaları bulur.
func (s *Service) prepare(x store.Schedule) (_ store.Schedule, seen map[string]store.Item, err error) {
	x.Goal = strings.TrimSpace(x.Goal)
	if err := jobs.Check(x.Goal, x.Minutes, x.Calls); err != nil {
		return x, nil, err
	}
	x.Note = ""
	switch x.Kind {
	case store.Once:
		if x.NextAt <= s.now().UnixMilli() {
			return x, nil, ErrInput
		}
		x.Minute, x.Weekdays, x.Folder = 0, 0, ""
	case store.Weekly:
		if x.Minute < 0 || x.Minute >= 24*60 || x.Weekdays < 1 || x.Weekdays > allDays {
			return x, nil, ErrInput
		}
		x.NextAt, x.Folder = next(x, s.now()).UnixMilli(), ""
	case store.OnFile:
		if err := knowledge.CheckFolder(x.Folder); err != nil {
			return x, nil, err
		}
		if seen, err = knowledge.Scan(x.Folder); err != nil {
			return x, nil, err
		}
		x.Minute, x.Weekdays, x.NextAt, x.AllowWeb = 0, 0, 0, false
	default:
		return x, nil, ErrInput
	}
	return x, seen, nil
}

// Enable kapalıyken gelen dosyaları ve geçen saatleri atlayarak açar.
func (s *Service) Enable(ctx context.Context, userID, id string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, err := s.store.Schedule(ctx, userID, id)
	if err != nil {
		return err
	}
	if on && !x.Enabled {
		switch x.Kind {
		case store.Once:
			if x.NextAt <= s.now().UnixMilli() {
				return ErrInput
			}
		case store.Weekly:
			x.NextAt = next(x, s.now()).UnixMilli()
		case store.OnFile:
			files, err := knowledge.Scan(x.Folder)
			if err != nil {
				return err
			}
			if err := s.store.SeeFiles(ctx, id, files); err != nil {
				return err
			}
		}
	}
	x.Enabled, x.Note = on, ""
	return s.store.SetSchedule(ctx, x)
}

// next haftalık görevin verilen andan sonraki ilk zamanıdır; yaz saatini takvim hesaplar.
func next(x store.Schedule, after time.Time) time.Time {
	for day := 0; ; day++ {
		at := time.Date(after.Year(), after.Month(), after.Day()+day, x.Minute/60, x.Minute%60, 0, 0, after.Location())
		if at.After(after) && x.Weekdays>>int(at.Weekday())&1 == 1 {
			return at
		}
	}
}

func (s *Service) check(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.store.DueSchedules(ctx, s.now().UnixMilli())
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("zamanlamalar okunamadı", "hata", err)
		}
		return
	}
	for _, x := range list {
		before := x
		start := s.timed
		if x.Kind == store.OnFile {
			start = s.watch
		}
		if err := start(ctx, &x); ctx.Err() != nil {
			return
		} else if errors.Is(err, knowledge.ErrFolderMissing) {
			x.Note = "folder_missing"
		} else if err != nil {
			slog.Error("zamanlanmış görev başlatılamadı", "zamanlama", x.ID, "hata", err)
			x.Note = runs.ErrorCode(err)
		}
		if x != before {
			if err := s.store.SetSchedule(ctx, x); err != nil && !errors.Is(err, store.ErrNotFound) {
				slog.Error("zamanlama kaydedilemedi", "zamanlama", x.ID, "hata", err)
			}
		}
	}
}

func (s *Service) timed(ctx context.Context, x *store.Schedule) error {
	due := x.NextAt
	busy, started, err := s.store.ScheduleState(ctx, x.ID, due)
	if err != nil {
		return err
	}
	x.Note = ""
	if !started && busy {
		x.Note = "busy"
	} else if !started {
		if err := s.start(ctx, *x, jobs.New{DueAt: due}); err != nil {
			return err // sıradaki an ilerlemez, sonraki bakışta yeniden denenir
		}
	}
	x.NextAt = 0
	if x.Kind == store.Weekly {
		x.NextAt = next(*x, s.now()).UnixMilli()
	} else {
		x.Enabled = false
	}
	return nil
}

func (s *Service) start(ctx context.Context, x store.Schedule, in jobs.New) error {
	if in.Goal == "" {
		in.Goal = x.Goal
	}
	in.Model, in.Minutes, in.Calls, in.AllowWeb, in.ScheduleID = x.Model, x.Minutes, x.Calls, x.AllowWeb, x.ID
	_, err := s.jobs.Create(ctx, x.UserID, in)
	return err
}

// watch klasöre gelen ilk oturmuş dosya için görev başlatır; önceki bitmeden yenisi başlamaz.
func (s *Service) watch(ctx context.Context, x *store.Schedule) error {
	found, err := knowledge.Scan(x.Folder)
	if err != nil {
		return err
	}
	seen, err := s.store.SeenFiles(ctx, x.ID)
	if err != nil {
		return err
	}
	fresh := map[string]store.Item{}
	for path, f := range found {
		if (seen[path] != store.SeenFile{Size: f.Size, ModifiedAt: f.ModifiedAt}) {
			fresh[path] = f
		}
	}
	before := s.pending[x.ID]
	s.pending[x.ID] = fresh
	x.Note = ""
	if len(fresh) == 0 {
		return nil
	}
	if busy, _, err := s.store.ScheduleState(ctx, x.ID, 0); err != nil || busy {
		return err
	}
	for _, path := range slices.Sorted(maps.Keys(fresh)) {
		f := fresh[path]
		if before[path] != f {
			continue // hâlâ yazılıyor olabilir
		}
		done := map[string]store.Item{path: f}
		parts, data, err := knowledge.ReadFile(ctx, filepath.Join(x.Folder, filepath.FromSlash(path)), f.Size)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			x.Note = documents.Code(err)
			if err := s.store.SeeFiles(ctx, x.ID, done); err != nil {
				return err
			}
			continue
		}
		file, err := s.store.AddFile(ctx, x.UserID, f.Name, f.Size, parts, data)
		if err != nil {
			return err
		}
		if err := s.start(ctx, *x, jobs.New{Goal: x.Goal + "\n\nGelen dosya: " + f.Name, FileID: file.ID}); err != nil {
			return err
		}
		return s.store.SeeFiles(ctx, x.ID, done)
	}
	return nil
}
