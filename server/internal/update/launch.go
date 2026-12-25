package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// SwitchCode alt süreçteki servisin "sürüm değişti, yeniden seç" çıkış kodudur.
const SwitchCode = 75

// Launcher elle açılan programdır: uygun sürümü çalıştırır, denenen sürüm tutmazsa eskisine döner.
type Launcher struct {
	Dir     *Dir
	Version string // bu programın sürümü
	Addr    string
	Args    []string
	// Self servisi bu süreçte çalıştırır. undoSince sıfır değilse geri alınan denemenin başladığı andır.
	Self func(ctx context.Context, undoSince int64) (again bool, err error)

	StartLimit, Steady, StopLimit, Beat time.Duration // sıfır: varsayılan
}

func or(d, usual time.Duration) time.Duration {
	if d == 0 {
		return usual
	}
	return d
}

func nowMilli() int64 { return time.Now().UnixMilli() }

func (l *Launcher) Run(ctx context.Context) error {
	var undo int64
	for ctx.Err() == nil {
		version, trial, err := l.Dir.next(l.Version)
		if err != nil {
			slog.Error("kurulu sürümler okunamadı, elle açılan sürüm çalışıyor", "hata", err)
			version, trial = "", false
		}
		if version == "" {
			again, err := l.Self(ctx, undo)
			if err != nil || !again {
				return err
			}
			undo = 0
			continue
		}
		started := nowMilli()
		code, kept, err := l.child(ctx, version, trial, undo)
		undo = 0
		switch {
		case ctx.Err() != nil:
			return nil
		case trial && !kept:
			slog.Error("yeni sürüm açılamadı, eskisine dönülüyor", "sürüm", version, "hata", err)
			if err := l.Dir.demote(version); err != nil {
				return err
			}
			undo = started
		case code == SwitchCode:
		case err != nil:
			return fmt.Errorf("sürüm %s durdu: %w", version, err)
		default:
			return nil
		}
	}
	return nil
}

// child sürümü alt süreç olarak çalıştırır. kept, denemeyi geçtiğini söyler.
func (l *Launcher) child(ctx context.Context, version string, trial bool, undo int64) (code int, kept bool, err error) {
	args := append(append([]string{}, l.Args...), "-worker")
	if undo != 0 {
		args = append(args, "-undo-since", strconv.FormatInt(undo, 10))
	}
	cmd := exec.Command(l.Dir.file(version, ServiceFile), args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	quiet(cmd)
	alive, err := cmd.StdinPipe() // kapanınca alt süreç düzgünce durur; bu program ölürse de kapanır
	if err != nil {
		return 0, false, err
	}
	if err := cmd.Start(); err != nil {
		return 0, false, err
	}
	slog.Info("kurulu sürüm açılıyor", "sürüm", version, "deneme", trial)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	stop := func() error {
		_ = alive.Close()
		select {
		case err := <-exited:
			return err
		case <-time.After(or(l.StopLimit, 30*time.Second)):
			_ = cmd.Process.Kill()
			return <-exited
		}
	}
	if trial {
		if err := l.watch(ctx, version, exited); err != nil {
			if !errors.Is(err, errExited) {
				_ = stop()
			}
			return 0, false, err
		}
		if err := l.Dir.promote(version); err != nil {
			slog.Error("yeni sürüm kaydedilemedi", "hata", err)
		}
		slog.Info("yeni sürüm denemeyi geçti", "sürüm", version)
	}
	select {
	case err = <-exited:
	case <-ctx.Done():
		err = stop()
	}
	return cmd.ProcessState.ExitCode(), true, err
}

var errExited = errors.New("kendiliğinden kapandı")

// watch sürüm Steady boyunca aralıksız sağlıklı görünene kadar bekler.
func (l *Launcher) watch(ctx context.Context, version string, exited chan error) error {
	deadline := time.Now().Add(or(l.StartLimit, 3*time.Minute))
	var since time.Time
	tick := time.NewTicker(or(l.Beat, time.Second))
	defer tick.Stop()
	for {
		select {
		case err := <-exited:
			exited <- err
			return fmt.Errorf("%w: %v", errExited, err)
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		if !l.healthy(ctx, version) {
			since = time.Time{}
			if time.Now().After(deadline) {
				return errors.New("sağlık cevabı vermedi")
			}
			continue
		}
		if since.IsZero() {
			since = time.Now()
		}
		if time.Since(since) >= or(l.Steady, 20*time.Second) {
			return nil
		}
	}
}

func (l *Launcher) healthy(ctx context.Context, version string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+l.Addr+"/api/v1/health", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var out struct{ Version, Status string }
	return resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&out) == nil && out.Version == version && out.Status == "ok"
}
