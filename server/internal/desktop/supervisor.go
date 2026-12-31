package desktop

import (
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

type State int

const (
	Starting State = iota
	Running
	Elsewhere // servisi başka bir pencere ya da girişten önceki görev çalıştırıyor
	Stopped
	Failing // servis kapanıp duruyor, yeniden deneniyor
)

// Supervisor servisi penceresiz çalıştırır, çökerse yeniden açar.
type Supervisor struct {
	Exe, Addr string
	Args      []string
	Log       string
	Changed   func(State)

	Beat, MinWait, MaxWait, StopLimit time.Duration // sıfır: varsayılan

	mu    sync.Mutex
	state State
}

func or(d, usual time.Duration) time.Duration {
	if d == 0 {
		return usual
	}
	return d
}

func (s *Supervisor) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Supervisor) set(x State) {
	s.mu.Lock()
	same := s.state == x
	s.state = x
	s.mu.Unlock()
	if !same && s.Changed != nil {
		s.Changed(x)
	}
}

// Healthy adreste asistanın cevap verdiğini söyler.
func Healthy(ctx context.Context, addr string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/v1/health", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Run servisi ctx bitene ya da servis istekle kapanana kadar ayakta tutar.
func (s *Supervisor) Run(ctx context.Context) error {
	defer s.set(Stopped)
	wait := or(s.MinWait, time.Second)
	for {
		if !s.waitTurn(ctx) {
			return nil
		}
		s.set(Starting)
		began := time.Now()
		err := s.once(ctx)
		if ctx.Err() != nil || err == nil { // hatasız çıkış: biri kapanmasını istedi
			return nil
		}
		s.set(Failing)
		if time.Since(began) > time.Minute {
			wait = or(s.MinWait, time.Second)
		}
		if !pause(ctx, wait) {
			return nil
		}
		wait = min(2*wait, or(s.MaxWait, time.Minute))
	}
}

// waitTurn çalışan başka bir servis varsa yerini boşaltmasını bekler. Elle açılmış servise dokunulmaz.
func (s *Supervisor) waitTurn(ctx context.Context) bool {
	for Healthy(ctx, s.Addr) {
		s.set(Elsewhere)
		Signal(s.Addr, YieldPort)
		if !pause(ctx, or(s.Beat, 2*time.Second)) {
			return false
		}
	}
	return ctx.Err() == nil
}

func (s *Supervisor) once(ctx context.Context) error {
	out, err := openLog(s.Log)
	if err != nil {
		return err
	}
	defer out.Close()
	cmd := exec.Command(s.Exe, s.Args...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Dir = filepath.Dir(s.Exe)
	// Penceresi olmayan bir konsolu olur; servisin açtığı programlar da onu kullanır, ekranda pencere belirmez.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	tick := time.NewTicker(or(s.Beat, 2*time.Second))
	defer tick.Stop()
	for {
		select {
		case err := <-exited:
			return err
		case <-tick.C:
			if s.State() != Running && Healthy(ctx, s.Addr) {
				s.set(Running)
			}
		case <-ctx.Done():
			if Signal(s.Addr, StopService) {
				select {
				case <-exited:
					return nil
				case <-time.After(or(s.StopLimit, 40*time.Second)):
				}
			}
			_ = cmd.Process.Kill()
			<-exited
			return nil
		}
	}
}

const maxLog = 5 << 20

// openLog günlüğe ekler; büyüyen dosya bir kez saklanıp yenisi başlar.
func openLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLog {
		if err := os.Rename(path, path+".old"); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}
