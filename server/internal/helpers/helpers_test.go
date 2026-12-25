package helpers

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

// Test programı, aldığı kapıda cevap veren yardımcı program yerine de geçer.
func TestMain(m *testing.M) {
	if port := os.Getenv("HELPER_PORT"); port != "" {
		http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, os.Getpid()) })
		_ = http.ListenAndServe("127.0.0.1:"+port, nil)
		return
	}
	os.Exit(m.Run())
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func source(t *testing.T, files map[string][]byte) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(files[r.URL.Path]))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInstallVerifiesUnpacksAndRemoves(t *testing.T) {
	var packed bytes.Buffer
	z := zip.NewWriter(&packed)
	f, _ := z.Create("Release/motor.exe")
	_, _ = f.Write([]byte("program"))
	z.Close()
	model := bytes.Repeat([]byte("m"), 1000)
	srv := source(t, map[string][]byte{"/p.zip": packed.Bytes(), "/m.bin": model})
	in := New(t.TempDir(), []Item{
		{ID: "motor", Kind: "speech-program", Files: []File{{URL: srv.URL + "/p.zip", SHA256: sum(packed.Bytes()), Size: int64(packed.Len()), Archive: true}}},
		{ID: "model", Kind: "speech-model", Files: []File{{Name: "m.bin", URL: srv.URL + "/m.bin", SHA256: sum(model), Size: 1000}}},
		{ID: "bozuk", Files: []File{{Name: "m.bin", URL: srv.URL + "/m.bin", SHA256: sum([]byte("başka")), Size: 1000}}},
	})
	ctx, quiet := context.Background(), func(engine.PullProgress) {}
	if in.Installed("motor") || in.Pull(ctx, "motor", quiet) != nil || !in.Installed("motor") {
		t.Fatal("program kurulmadı")
	}
	if path, err := in.Find("motor", "motor.exe"); err != nil || filepath.Base(path) != "motor.exe" {
		t.Fatal(path, err)
	}
	// Yarım kalan dosya kaldığı yerden sürer.
	part := filepath.Join(in.dir, "model.part")
	_ = os.MkdirAll(part, 0o700)
	_ = os.WriteFile(filepath.Join(part, "m.bin"), model[:400], 0o600)
	var last engine.PullProgress
	if err := in.Pull(ctx, "model", func(p engine.PullProgress) { last = p }); err != nil || last.Completed != 1000 || last.Total != 1000 {
		t.Fatal(err, last)
	}
	if err := in.Pull(ctx, "bozuk", quiet); !errors.Is(err, ErrChecksum) || in.Installed("bozuk") {
		t.Fatal("özeti tutmayan dosya kabul edildi:", err)
	}
	if err := in.Pull(ctx, "yok", quiet); !errors.Is(err, engine.ErrModelNotFound) {
		t.Fatal(err)
	}
	if err := in.Remove("model"); err != nil || in.Installed("model") {
		t.Fatal("silinmedi", err)
	}
	if err := in.Remove("../motor"); err == nil {
		t.Fatal("listede olmayan ad silindi")
	}
}

func TestInstallOpensTarBz2(t *testing.T) {
	packed, err := os.ReadFile("testdata/voice.tar.bz2") // ses/tokens.txt
	if err != nil {
		t.Fatal(err)
	}
	srv := source(t, map[string][]byte{"/v.tar.bz2": packed})
	in := New(t.TempDir(), []Item{{ID: "ses", Files: []File{{URL: srv.URL + "/v.tar.bz2", SHA256: sum(packed), Archive: true}}}})
	if err := in.Pull(context.Background(), "ses", func(engine.PullProgress) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Find("ses", "tokens.txt"); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveCannotEscapeItsFolder(t *testing.T) {
	var packed bytes.Buffer
	z := zip.NewWriter(&packed)
	f, _ := z.Create("../../kaçak.exe")
	_, _ = f.Write([]byte("x"))
	z.Close()
	srv := source(t, map[string][]byte{"/p.zip": packed.Bytes()})
	in := New(t.TempDir(), []Item{{ID: "motor", Files: []File{{URL: srv.URL + "/p.zip", SHA256: sum(packed.Bytes()), Archive: true}}}})
	if err := in.Pull(context.Background(), "motor", func(engine.PullProgress) {}); err == nil || in.Installed("motor") {
		t.Fatal("klasörden çıkan arşiv açıldı")
	}
}

func TestServerStartsOnceSwitchesAndStopsWhenIdle(t *testing.T) {
	s := NewServer(300 * time.Millisecond)
	defer s.Stop()
	start := func(port, _ string) *exec.Cmd {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "HELPER_PORT="+port)
		return cmd
	}
	var addr string
	call := func(key string) string {
		var pid string
		err := s.Use(context.Background(), key, start, func(base string) error {
			addr = base
			r, err := http.Get(base)
			if err != nil {
				return err
			}
			defer r.Body.Close()
			b := new(bytes.Buffer)
			_, _ = b.ReadFrom(r.Body)
			pid = b.String()
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return pid
	}
	first := call("a")
	if call("a") != first {
		t.Fatal("çalışan program yeniden başlatıldı")
	}
	if call("b") == first {
		t.Fatal("başka modelde eski program kullanıldı")
	}
	time.Sleep(900 * time.Millisecond)
	if c, err := net.Dial("tcp", addr[len("http://"):len("http://")+len("127.0.0.1:00000")]); err == nil {
		c.Close()
		t.Fatal("boşta kalan program kapanmadı")
	}
	broken := func(string, string) *exec.Cmd { return exec.Command(os.Args[0], "-test.run=^$") }
	if err := s.Use(context.Background(), "c", broken, func(string) error { return nil }); !errors.Is(err, ErrStart) {
		t.Fatal("açılmayan program bildirilmedi:", err)
	}
}
