package desktop

import (
	"context"
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// TestMain gözetilen servisin yerine geçer: HUB_FAKE doluysa sağlık cevabı verip kapatma isteğini bekler.
func TestMain(m *testing.M) {
	if mode := os.Getenv("HUB_FAKE"); mode != "" {
		os.Exit(fake(mode, os.Getenv("HUB_FAKE_ADDR"), os.Getenv("HUB_FAKE_COUNT")))
	}
	os.Exit(m.Run())
}

func fake(mode, addr, count string) int {
	f, _ := os.OpenFile(count, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("x")
	f.Close()
	fmt.Println("servis günlüğü")
	if info, _ := os.Stat(count); mode == "crash" && info.Size() < 3 {
		return 1
	}
	stop, _, err := Listen(context.Background(), addr, StopService)
	if err != nil {
		return 1
	}
	go func() {
		_ = http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	}()
	<-stop
	return 0
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("olmadı: %s", what)
}

func TestSignalReachesListener(t *testing.T) {
	addr := freeAddr(t)
	if Signal(addr, StopService) {
		t.Fatal("dinleyen yokken iletildi")
	}
	ctx, cancel := context.WithCancel(context.Background())
	got, first, err := Listen(ctx, addr, StopService)
	if err != nil || !first {
		t.Fatalf("first=%v err=%v", first, err)
	}
	if _, first, err := Listen(ctx, addr, StopService); err != nil || first {
		t.Fatalf("ikinci dinleyici ilk sayıldı: %v %v", first, err)
	}
	if Signal(addr, YieldPort) {
		t.Fatal("başka sinyal iletildi")
	}
	cancel()
	until(t, "ad bırakılmalı", func() bool { return !Signal(addr, StopService) })
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if got, _, err = Listen(ctx, addr, StopService); err != nil || !Signal(addr, StopService) {
		t.Fatalf("iletilmedi: %v", err)
	}
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("sinyal gelmedi")
	}
}

func watched(t *testing.T, mode string) (*Supervisor, string) {
	t.Helper()
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	s := &Supervisor{Exe: os.Args[0], Addr: freeAddr(t), Log: filepath.Join(dir, "logs", "hub.log"), Beat: 50 * time.Millisecond, MinWait: 10 * time.Millisecond}
	t.Setenv("HUB_FAKE", mode)
	t.Setenv("HUB_FAKE_ADDR", s.Addr)
	t.Setenv("HUB_FAKE_COUNT", count)
	return s, count
}

func TestSupervisorRestartsCrashedService(t *testing.T) {
	s, count := watched(t, "crash")
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	until(t, "üçüncü açılışta çalışmalı", func() bool { return s.State() == Running })
	if raw, _ := os.ReadFile(count); len(raw) != 3 {
		t.Fatalf("%d kez açıldı", len(raw))
	}
	stop()
	if err := <-done; err != nil || s.State() != Stopped || Healthy(context.Background(), s.Addr) {
		t.Fatalf("kapanmadı: %v %v", err, s.State())
	}
	if raw, _ := os.ReadFile(s.Log); strings.Count(string(raw), "servis günlüğü") != 3 {
		t.Fatalf("günlük: %q", raw)
	}
}

func TestSupervisorEndsWhenServiceIsAskedToStop(t *testing.T) {
	s, count := watched(t, "ok")
	done := make(chan error, 1)
	go func() { done <- s.Run(context.Background()) }()
	until(t, "çalışmalı", func() bool { return s.State() == Running })
	if !Signal(s.Addr, StopService) {
		t.Fatal("servis dinlemiyor")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(count); len(raw) != 1 {
		t.Fatalf("istekle kapanan servis yeniden açıldı: %d", len(raw))
	}
}

func TestSupervisorWaitsForServiceAlreadyRunning(t *testing.T) {
	s, count := watched(t, "ok")
	other := &http.Server{Addr: s.Addr, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = other.Serve(ln) }()
	yield, _, err := Listen(t.Context(), s.Addr, YieldPort)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-yield:
	case <-time.After(5 * time.Second):
		t.Fatal("yer istenmedi")
	}
	if _, err := os.Stat(count); err == nil || s.State() != Elsewhere {
		t.Fatalf("beklemeden açtı: %v", s.State())
	}
	_ = other.Close()
	until(t, "yer boşalınca açılmalı", func() bool { return s.State() == Running })
	stop()
	<-done
}

func TestStartupRespectsTaskManagerChoice(t *testing.T) {
	s := Startup{Name: fmt.Sprintf("local-ai-hub-test-%d", os.Getpid())}
	t.Cleanup(func() { _ = s.Disable() })
	if s.Enabled() {
		t.Fatal("kurulmadan açık")
	}
	if err := s.Enable(`"C:\x y\a.exe" -background`); err != nil || !s.Enabled() {
		t.Fatalf("açılmadı: %v", err)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.SetBinaryValue(s.Name, []byte{3, 0, 0, 0}); err != nil || s.Enabled() {
		t.Fatalf("Görev Yöneticisi'nden kapatılan açık sayıldı: %v", err)
	}
	if err := s.Enable("a.exe"); err != nil || !s.Enabled() {
		t.Fatalf("yeniden açılmadı: %v", err)
	}
	if err := s.Disable(); err != nil || s.Enabled() {
		t.Fatalf("kapanmadı: %v", err)
	}
}

func TestBootTaskRunsAsUserWithoutPassword(t *testing.T) {
	text, err := BootTask("S-1-5-21-1", `C:\A & B\tray.exe`, []string{"-boot", "-data", `D:\my data`})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Principals struct {
			Principal struct{ UserId, LogonType, RunLevel string }
		}
		Actions struct {
			Exec struct{ Command, Arguments string }
		}
		Triggers struct{ BootTrigger *struct{} }
	}
	d := xml.NewDecoder(strings.NewReader(strings.Replace(text, "UTF-16", "UTF-8", 1)))
	if err := d.Decode(&got); err != nil {
		t.Fatal(err)
	}
	p, e := got.Principals.Principal, got.Actions.Exec
	if p.UserId != "S-1-5-21-1" || p.LogonType != "S4U" || p.RunLevel != "LeastPrivilege" || got.Triggers.BootTrigger == nil {
		t.Fatalf("%+v", got)
	}
	if e.Command != `C:\A & B\tray.exe` || e.Arguments != `-boot -data "D:\my data"` {
		t.Fatalf("%+v", e)
	}
}

func TestInstallAndRemove(t *testing.T) {
	root := t.TempDir()
	x := Install{Name: fmt.Sprintf("local-ai-hub-test-%d", os.Getpid()), Dir: filepath.Join(root, "Prog ram"), Menu: root, Version: "1.2.3", Addr: freeAddr(t), Args: []string{"-data", filepath.Join(root, "ver i")}}
	t.Cleanup(func() { _ = x.Remove() })
	files := map[string][]byte{ServiceExe: []byte("bir"), TrayExe: []byte("iki")}
	if err := x.Apply(files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(x.shortcut()); err != nil {
		t.Fatal(err)
	}
	start := Startup{x.Name}
	if !start.Enabled() || !x.installed() {
		t.Fatal("kayıtlar yazılmadı")
	}
	// Kullanıcı açılışta başlamayı kapattıysa üzerine kurmak onu açmaz.
	if err := start.Disable(); err != nil {
		t.Fatal(err)
	}
	files[ServiceExe] = []byte("yeni")
	if err := x.Apply(files); err != nil || start.Enabled() {
		t.Fatalf("seçim korunmadı: %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(x.Dir, ServiceExe)); string(raw) != "yeni" {
		t.Fatalf("dosya yenilenmedi: %q", raw)
	}
	mine := filepath.Join(x.Dir, "benim.txt")
	if err := os.WriteFile(mine, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := x.Remove(); err != nil || x.installed() {
		t.Fatalf("kaldırılmadı: %v", err)
	}
	left, _ := os.ReadDir(x.Dir)
	if len(left) != 1 || left[0].Name() != "benim.txt" {
		t.Fatalf("kalanlar: %v", left)
	}
}
