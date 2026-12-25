package library

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

type fakePuller struct {
	steps chan engine.PullProgress
	err   error
}

func (f *fakePuller) Pull(ctx context.Context, _ string, on func(engine.PullProgress)) error {
	for {
		select {
		case p, ok := <-f.steps:
			if !ok {
				return f.err
			}
			on(p)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func setup(t *testing.T, free int64) (*Downloads, *fakePuller) {
	f := &fakePuller{steps: make(chan engine.PullProgress)}
	d := New(f, func() (int64, error) { return free, nil })
	t.Cleanup(d.Shutdown)
	return d, f
}

func waitFor(t *testing.T, d *Downloads, ok func(Download) bool) Download {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if l := d.List(); len(l) > 0 && ok(l[0]) {
			return l[0]
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("beklenen durum gelmedi: %+v", d.List())
	return Download{}
}

func TestNameRules(t *testing.T) {
	for _, n := range []string{"qwen3.5:9b", "bge-m3", "gemma4:e4b-q4_K_M"} {
		if !ValidName(n) {
			t.Errorf("%s reddedildi", n)
		}
	}
	for _, n := range []string{"", "hf.co/x/y", "biri/model", "http://a", "../a", "a b", "gpt-oss:120b-cloud", "glm:cloud", "a:b:c"} {
		if ValidName(n) {
			t.Errorf("%s kabul edildi", n)
		}
	}
}

func TestDownloadReportsProgressAndCompletes(t *testing.T) {
	d, f := setup(t, 100<<30)
	if err := d.Start("m:1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Start("baska"); !errors.Is(err, ErrBusy) {
		t.Fatalf("ikinci indirme: %v", err)
	}
	f.steps <- engine.PullProgress{Digest: "a", Total: 100, Completed: 40}
	f.steps <- engine.PullProgress{Digest: "b", Total: 50, Completed: 10}
	f.steps <- engine.PullProgress{Digest: "a", Total: 100, Completed: 100}
	got := waitFor(t, d, func(x Download) bool { return x.Completed == 110 })
	if got.Total != 150 || got.Status != Running {
		t.Fatalf("%+v", got)
	}
	close(f.steps)
	waitFor(t, d, func(x Download) bool { return x.Status == Complete })
}

func TestCancelThenRestart(t *testing.T) {
	d, _ := setup(t, 100<<30)
	_ = d.Start("m")
	if !d.Cancel("m") {
		t.Fatal("iptal edilemedi")
	}
	waitFor(t, d, func(x Download) bool { return x.Status == Cancelled })
	if err := d.Start("m"); err != nil {
		t.Fatalf("yeniden başlatılamadı: %v", err)
	}
	if n := len(d.List()); n != 1 {
		t.Fatalf("aynı model %d kez listelendi", n)
	}
}

func TestStopsWhenDiskIsTooSmall(t *testing.T) {
	d, f := setup(t, 5<<30)
	_ = d.Start("m")
	f.steps <- engine.PullProgress{Digest: "a", Total: 4 << 30, Completed: 1}
	if got := waitFor(t, d, func(x Download) bool { return x.Status == Failed }); got.ErrorCode != "disk_full" {
		t.Fatalf("%+v", got)
	}
}

func TestFailureCarriesCode(t *testing.T) {
	d, f := setup(t, 100<<30)
	f.err = engine.ErrModelNotFound
	_ = d.Start("m")
	close(f.steps)
	if got := waitFor(t, d, func(x Download) bool { return x.Status == Failed }); got.ErrorCode != "model_not_found" {
		t.Fatalf("%+v", got)
	}
}
