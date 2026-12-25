// Package library model indirmelerini istemciden bağımsız yürütür (ADR-0007).
package library

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
)

const (
	Running   = "running"
	Complete  = "complete"
	Cancelled = "cancelled"
	Failed    = "failed"

	diskMargin = 2 << 30
)

var (
	ErrBusy     = errors.New("başka bir indirme sürüyor")
	ErrBadName  = errors.New("model adı geçersiz")
	ErrDiskFull = errors.New("diskte yer yok")

	namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(:[A-Za-z0-9][A-Za-z0-9._-]*)?$`)
)

type Puller interface {
	Pull(ctx context.Context, name string, onProgress func(engine.PullProgress)) error
}

type Download struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	ErrorCode string `json:"errorCode,omitempty"`
	Total     int64  `json:"total"`
	Completed int64  `json:"completed"`
}

type Downloads struct {
	puller Puller
	free   func() (int64, error)

	mu     sync.Mutex
	items  []*item // en yeni başta
	wg     sync.WaitGroup
	closed bool
}

type item struct {
	Download
	cancel context.CancelCauseFunc
	layers map[string]engine.PullProgress
}

func New(p Puller, free func() (int64, error)) *Downloads {
	return &Downloads{puller: p, free: free}
}

// ValidName yalnızca resmî kitaplıktaki yerel model adlarını kabul eder.
func ValidName(name string) bool {
	return namePattern.MatchString(name) && !strings.HasSuffix(name, "cloud")
}

func (d *Downloads) Start(name string) error {
	if !ValidName(name) {
		return ErrBadName
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	kept := []*item{}
	for _, it := range d.items {
		if it.Status == Running {
			return ErrBusy
		}
		if it.Name != name {
			kept = append(kept, it)
		}
	}
	if d.closed {
		return ErrBusy
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	it := &item{Download: Download{Name: name, Status: Running}, cancel: cancel, layers: map[string]engine.PullProgress{}}
	d.items = append([]*item{it}, kept...)
	d.wg.Add(1)
	go d.run(ctx, it)
	return nil
}

func (d *Downloads) run(ctx context.Context, it *item) {
	defer d.wg.Done()
	err := d.puller.Pull(ctx, it.Name, func(p engine.PullProgress) {
		d.mu.Lock()
		defer d.mu.Unlock()
		_, known := it.layers[p.Digest]
		it.layers[p.Digest] = p
		it.Total, it.Completed = 0, 0
		for _, l := range it.layers {
			it.Total += l.Total
			it.Completed += l.Completed
		}
		if known {
			return
		}
		if free, err := d.free(); err == nil && it.Total-it.Completed+diskMargin > free {
			it.cancel(ErrDiskFull)
		}
	})
	if errors.Is(context.Cause(ctx), ErrDiskFull) {
		err = ErrDiskFull
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case err == nil:
		it.Status, it.Completed = Complete, it.Total
	case errors.Is(err, context.Canceled):
		it.Status = Cancelled
	default:
		it.Status, it.ErrorCode = Failed, code(err)
		slog.Error("indirme başarısız", "model", it.Name, "hata", err)
	}
	it.cancel(nil)
}

func code(err error) string {
	switch {
	case errors.Is(err, ErrDiskFull):
		return "disk_full"
	case errors.Is(err, helpers.ErrChecksum):
		return "bad_checksum"
	case errors.Is(err, helpers.ErrSource):
		return "source_unavailable"
	case errors.Is(err, engine.ErrModelNotFound):
		return "model_not_found"
	case errors.Is(err, engine.ErrUnavailable):
		return "engine_unavailable"
	default:
		return "download_failed"
	}
}

func (d *Downloads) Cancel(name string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, it := range d.items {
		if it.Name == name && it.Status == Running {
			it.cancel(nil)
			return true
		}
	}
	return false
}

func (d *Downloads) List() []Download {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Download, len(d.items))
	for i, it := range d.items {
		out[i] = it.Download
	}
	return out
}

func (d *Downloads) Shutdown() {
	d.mu.Lock()
	d.closed = true
	for _, it := range d.items {
		it.cancel(nil)
	}
	d.mu.Unlock()
	d.wg.Wait()
}
