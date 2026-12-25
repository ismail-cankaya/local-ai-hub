package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Sınama programı kendini "kurulu sürüm" yerine kopyalar; sürümün davranışı klasördeki dosyadan okunur.
func TestMain(m *testing.M) {
	if addr := os.Getenv("FAKE_HUB"); addr != "" {
		fakeHub(addr)
		return
	}
	os.Exit(m.Run())
}

func fakeHub(addr string) {
	exe, _ := os.Executable()
	version := filepath.Base(filepath.Dir(exe))
	how, _ := os.ReadFile(filepath.Join(filepath.Dir(exe), "how"))
	log, _ := os.OpenFile(filepath.Join(filepath.Dir(exe), "..", "log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintln(log, version, strings.Join(os.Args[1:], " "))
	if string(how) == "crash" {
		os.Exit(1)
	}
	if string(how) == "wrong" {
		version = "0.0.1"
	}
	if string(how) != "silent" {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			os.Exit(2)
		}
		go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]string{"version": version, "status": "ok"})
		}))
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	fmt.Fprintln(log, version, "kapandı")
}

func put(t *testing.T, d *Dir, version, how string) {
	t.Helper()
	exe, _ := os.Executable()
	body, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(d.path, version), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile(d.file(version, ServiceFile), body, 0o700), os.WriteFile(d.file(version, "how"), []byte(how), 0o600)); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if err := d.change(func(s *state) {
		if s.Hashes == nil {
			s.Hashes = map[string]string{}
		}
		s.Hashes[version], s.Trial, s.Attempts = hex.EncodeToString(sum[:]), version, 0
	}); err != nil {
		t.Fatal(err)
	}
}

func launch(t *testing.T, d *Dir, self func(ctx context.Context, undo int64) (bool, error)) (*Launcher, func() error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	t.Setenv("FAKE_HUB", addr)
	l := &Launcher{Dir: d, Version: "1.0.0", Addr: addr, Args: []string{"-x"}, Self: self, StartLimit: 3 * time.Second, Steady: 200 * time.Millisecond, StopLimit: 5 * time.Second, Beat: 20 * time.Millisecond}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	return l, func() error { stop(); return <-done }
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("olmadı: " + what)
		}
	}
}

func TestGoodVersionIsKeptAndStartsAgain(t *testing.T) {
	d := NewDir(t.TempDir())
	put(t, d, "1.1.0", "")
	_, stop := launch(t, d, func(context.Context, int64) (bool, error) { t.Error("eski sürüm çalıştı"); return false, nil })
	wait(t, "yeni sürüm tutuldu", func() bool { s, _ := d.read(); return s.Current == "1.1.0" && s.Trial == "" })
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(d.path, "log"))
	if !strings.Contains(string(log), "1.1.0 -x -worker") || !strings.Contains(string(log), "kapandı") {
		t.Fatalf("%s", log)
	}
	if v, trial, _ := d.next("1.0.0"); v != "1.1.0" || trial {
		t.Fatal(v, trial)
	}
	if v, _, _ := d.next("1.2.0"); v != "" {
		t.Fatal("elle kurulan daha yeni program kullanılmadı: " + v)
	}
	if err := os.WriteFile(d.file("1.1.0", ServiceFile), []byte("bozuk"), 0o700); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := d.next("1.0.0"); v != "" {
		t.Fatal("bozulmuş dosya çalıştırılacaktı")
	}
}

func TestBrokenVersionFallsBack(t *testing.T) {
	for _, how := range []string{"crash", "silent", "wrong"} {
		t.Run(how, func(t *testing.T) {
			d := NewDir(t.TempDir())
			put(t, d, "1.1.0", how)
			undone := make(chan int64, 1)
			_, stop := launch(t, d, func(ctx context.Context, undo int64) (bool, error) {
				undone <- undo
				<-ctx.Done()
				return false, nil
			})
			select {
			case undo := <-undone:
				if undo == 0 {
					t.Fatal("eski sürüme denemenin geri alındığı söylenmedi")
				}
			case <-time.After(20 * time.Second):
				t.Fatal("eski sürüme dönülmedi")
			}
			s, _ := d.read()
			if s.Failed == nil || s.Failed.Version != "1.1.0" || s.Trial != "" || s.Current != "" {
				t.Fatalf("%+v", s)
			}
			if err := stop(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFallsBackToTheInstalledVersionNotTheOldest(t *testing.T) {
	d := NewDir(t.TempDir())
	put(t, d, "1.1.0", "")
	if err := d.promote("1.1.0"); err != nil {
		t.Fatal(err)
	}
	put(t, d, "1.2.0", "crash")
	_, stop := launch(t, d, func(context.Context, int64) (bool, error) { t.Error("en eski sürüm çalıştı"); return false, nil })
	log := func() string { b, _ := os.ReadFile(filepath.Join(d.path, "log")); return string(b) }
	wait(t, "1.1.0 döndü", func() bool { return strings.Contains(log(), "1.1.0 -x -worker -undo-since") })
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestInterruptedTrialIsNotRepeatedForever(t *testing.T) {
	d := NewDir(t.TempDir())
	put(t, d, "1.1.0", "")
	for range maxAttempts {
		if v, trial, _ := d.next("1.0.0"); v != "1.1.0" || !trial {
			t.Fatal(v, trial)
		}
	}
	if v, _, _ := d.next("1.0.0"); v != "" {
		t.Fatal("yarım kalan deneme bitmiyor")
	}
}

// site GitHub sürüm sayfasını taklit eder.
type site struct {
	*httptest.Server
	files map[string][]byte
}

func publish(t *testing.T, key ed25519.PrivateKey, version string) *site {
	x := &site{files: map[string][]byte{}}
	exe, app := []byte("program "+version), []byte("uygulama "+version)
	file := func(b []byte) File { h := sha256.Sum256(b); return File{int64(len(b)), hex.EncodeToString(h[:])} }
	signed, err := Sign(Release{version, map[string]File{ServiceFile: file(exe), AppFile: file(app)}}, key)
	if err != nil {
		t.Fatal(err)
	}
	x.files["/latest/download/"+Manifest] = signed
	x.files["/download/v"+version+"/"+ServiceFile] = exe
	x.files["/download/v"+version+"/"+AppFile] = app
	x.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := x.files[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(x.Close)
	return x
}

func TestInstall(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	pub := base64.StdEncoding.EncodeToString(public)
	d := NewDir(t.TempDir())
	var busy atomic.Bool
	var switched atomic.Int32
	updater := func(x *site) *Updater {
		u := NewUpdater(d, "1.0.0", x.URL, pub, busy.Load, func() { switched.Add(1) })
		t.Cleanup(u.Shutdown)
		return u
	}
	for version, want := range map[string]string{"1.0.0": "", "0.9.9": "", "1.0.1": "1.0.1", "1.10.0": "1.10.0"} {
		u := updater(publish(t, key, version))
		if err := u.Check(t.Context()); err != nil || u.State().Latest != want {
			t.Fatal(version, u.State(), err)
		}
	}
	if err := updater(publish(t, stranger, "2.0.0")).Check(t.Context()); !errors.Is(err, ErrSignature) {
		t.Fatal(err)
	}
	none := publish(t, key, "2.0.0")
	clear(none.files)
	if err := updater(none).Check(t.Context()); !errors.Is(err, ErrNone) {
		t.Fatal(err)
	}
	if err := NewUpdater(d, "dev", "", pub, nil, nil).Check(t.Context()); !errors.Is(err, ErrOff) {
		t.Fatal(err)
	}

	bad := publish(t, key, "1.1.0")
	bad.files["/download/v1.1.0/"+ServiceFile] = []byte("PROGRAM 1.1.0")
	u := updater(bad)
	if err := errors.Join(u.Check(t.Context()), u.Install()); err != nil {
		t.Fatal(err)
	}
	wait(t, "değiştirilmiş dosya reddedildi", func() bool { return u.State().ErrorCode == "update_signature" })
	if _, err := os.Stat(d.file("1.1.0", ServiceFile)); err == nil || switched.Load() != 0 {
		t.Fatal("değiştirilmiş dosya kaldı")
	}

	busy.Store(true)
	u = updater(publish(t, key, "1.1.0"))
	if err := errors.Join(u.Check(t.Context()), u.Install()); err != nil {
		t.Fatal(err)
	}
	if err := u.Install(); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	wait(t, "süren iş beklendi", func() bool { return u.State().Phase == PhaseWaiting })
	if s, _ := d.read(); s.Trial != "" || switched.Load() != 0 {
		t.Fatal("iş sürerken sürüm değişti")
	}
	busy.Store(false)
	wait(t, "sürüm değişti", func() bool { return switched.Load() == 1 })
	if s := u.State(); s.Done != s.Total || s.Total == 0 {
		t.Fatalf("%+v", s)
	}
	if v, trial, _ := d.next("1.0.0"); v != "1.1.0" || !trial {
		t.Fatal(v, trial)
	}
	// Geri alınan sürüm yeniden önerilmez.
	if err := d.demote("1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := u.Check(t.Context()); err != nil || u.State().Latest != "" || u.State().Failed == nil {
		t.Fatalf("%v %+v", err, u.State())
	}
}

func TestVersionCannotLeaveTheFolder(t *testing.T) {
	for _, v := range []string{"", "1.2", "1.2.3.4", "../..", "1.2.x", "01.2.3", "1.2.-3", "+1.2.3"} {
		if _, ok := parse(v); ok {
			t.Errorf("%q kabul edildi", v)
		}
	}
}
