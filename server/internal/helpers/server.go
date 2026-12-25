package helpers

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"sync"
	"time"
)

// Run kısa ömürlü bir programı pencere açmadan çalıştırır; servis kapanırsa o da kapanır.
func Run(cmd *exec.Cmd) (output []byte, err error) { return RunWatching(cmd, nil) }

const keepOutput = 64 << 10

// watched çıktının sonunu saklar ve biten satırları bildirir; ilerleme çubukları satırı \r ile bitirir.
type watched struct {
	kept, line []byte
	onLine     func(string)
}

func (w *watched) Write(p []byte) (int, error) {
	if w.kept = append(w.kept, p...); len(w.kept) > 2*keepOutput {
		w.kept = append(w.kept[:0], w.kept[len(w.kept)-keepOutput:]...)
	}
	if w.onLine == nil {
		return len(p), nil
	}
	w.line = append(w.line, p...)
	for {
		i := bytes.IndexAny(w.line, "\r\n")
		if i < 0 {
			return len(p), nil
		}
		if i > 0 {
			w.onLine(string(w.line[:i]))
		}
		w.line = w.line[i+1:]
	}
}

// RunWatching programın yazdığı her satırı onLine'a da verir.
func RunWatching(cmd *exec.Cmd, onLine func(string)) (output []byte, err error) {
	out := &watched{onLine: onLine}
	cmd.Stdout, cmd.Stderr = out, out
	hide(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStart, err)
	}
	bind(cmd.Process.Pid)
	err = cmd.Wait()
	return out.kept, err
}

var ErrStart = errors.New("yardımcı program açılamadı")

const startLimit = 2 * time.Minute // büyük model diskten okunurken

// Server istek gelince açılan, boşta kalınca kapanan yardımcı programdır. İşleri sırayla yapar.
type Server struct {
	idle time.Duration
	turn chan struct{} // sıra

	mu     sync.Mutex // run ve timer
	run    *process
	timer  *time.Timer
	closed bool
}

type process struct {
	cmd    *exec.Cmd
	key    string
	base   string
	exited chan struct{}
}

func NewServer(idle time.Duration) *Server {
	return &Server{idle: idle, turn: make(chan struct{}, 1)}
}

// Use fn'i çalışan programın adresiyle çağırır; key değişmişse programı yeniden açar.
// Adres rastgele bir kapı ve yoldur: program giriş istemez, ziyaret edilen bir site onu bulamamalıdır.
func (s *Server) Use(ctx context.Context, key string, start func(port, path string) *exec.Cmd, fn func(base string) error) error {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
	}
	run, closed := s.run, s.closed
	s.mu.Unlock()
	if closed {
		return ErrStart
	}
	if run == nil || run.key != key || run.dead() {
		s.kill()
		var err error
		if run, err = s.open(ctx, key, start); err != nil {
			return err
		}
	}
	err := fn(run.base)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return err
	}
	s.timer = time.AfterFunc(s.idle, func() {
		select {
		case s.turn <- struct{}{}: // yeni bir iş başladıysa kapatma
			s.kill()
			<-s.turn
		default:
		}
	})
	return err
}

func (p *process) dead() bool {
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}

func (s *Server) open(ctx context.Context, key string, start func(port, path string) *exec.Cmd) (*process, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr := ln.Addr().String()
	ln.Close()
	_, port, _ := net.SplitHostPort(addr)
	path := "/" + rand.Text()
	cmd := start(port, path)
	hide(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStart, err)
	}
	bind(cmd.Process.Pid)
	run := &process{cmd: cmd, key: key, base: "http://" + addr + path, exited: make(chan struct{})}
	go func() {
		err := cmd.Wait()
		slog.Info("yardımcı program kapandı", "program", key, "sonuç", err)
		close(run.exited)
	}()
	s.mu.Lock()
	s.run = run
	closed := s.closed
	s.mu.Unlock()
	if closed {
		s.kill()
		return nil, ErrStart
	}
	limit := time.After(startLimit)
	for {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			c.Close()
			return run, nil
		}
		select {
		case <-run.exited:
			return nil, ErrStart
		case <-limit:
			s.kill()
			return nil, ErrStart
		case <-ctx.Done():
			s.kill()
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (s *Server) kill() {
	s.mu.Lock()
	run := s.run
	s.run = nil
	s.mu.Unlock()
	if run != nil {
		_ = run.cmd.Process.Kill()
		<-run.exited
	}
}

// Stop süren işi de keser.
func (s *Server) Stop() {
	s.mu.Lock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
	s.kill()
}
