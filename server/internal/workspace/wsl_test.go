package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
)

// TestClosedEnvironment gerçek WSL'de çalışır; ortam klasörü HUB_TEST_WSL ile verilir.
func TestClosedEnvironment(t *testing.T) {
	dir := os.Getenv("HUB_TEST_WSL")
	if dir == "" {
		t.Skip("HUB_TEST_WSL verilmedi")
	}
	w := NewWSL(dir, false, helpers.New(filepath.Join(dir, "helpers"), Catalog))
	t.Cleanup(w.Shutdown)
	if !w.Ready() {
		if err := w.Install([]string{"python"}); err != nil {
			t.Fatal(err)
		}
		w.wg.Wait()
	}
	if s := w.State(); s.Status != "ready" {
		t.Fatalf("%+v", s)
	}
	const id = "DENEME"
	home := t.TempDir()
	files, err := os.OpenRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	for name, body := range map[string]string{"a.txt": "a", "sil.txt": "x", ".gitignore": "gizli/\n", "ç ş/ğ.txt": "türkçe", "x.sh": "#!/bin/sh\necho betik\n"} {
		if err := put(files, name, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	changed := map[string]string{}
	run := func(command string, network bool) Outcome {
		t.Helper()
		clear(changed)
		var back func(string, []byte) error
		if !network {
			back = func(name string, data []byte) error {
				changed[name] = string(data)
				if data == nil {
					changed[name] = "(silindi)"
				}
				return nil
			}
		}
		out, err := w.Run(context.Background(), id, command, files, network, back)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	if out := run("echo kurulu > ~/iz; echo m > modul; wget -q -T 10 -O- http://example.com | grep -c Example", true); out.Code != 0 {
		t.Fatalf("hazırlıkta ağ yok: %+v", out)
	}
	out := run(`./x.sh; cat "ç ş/ğ.txt" ~/iz modul; echo b >> a.txt; rm sil.txt; mkdir gizli; echo g > gizli/g; echo yeni > yeni.txt; ln -s /etc/passwd bag; exit 3`, false)
	if out.Code != 3 || out.Output != "betik\ntürkçekurulu\nm\n" {
		t.Fatalf("%+v", out)
	}
	if len(changed) != 4 || changed["a.txt"] != "ab\n" || changed["sil.txt"] != "(silindi)" || changed["yeni.txt"] != "yeni\n" || changed["modul"] != "m\n" {
		t.Fatalf("%q", changed)
	}

	for name, command := range map[string]string{
		"internet":           "wget -q -T 5 -O- http://1.1.1.1",
		"ad çözme":           "nslookup example.com",
		"Windows'un servisi": "for a in $(ip route | cut -d' ' -f3) 127.0.0.1 10.0.2.2; do wget -q -T 3 -O- http://$a:11434 && exit 0; done; exit 1",
		"Windows diskleri":   "ls -A /mnt | grep .",
		"disk bağlama":       "mkdir -p /tmp/c && mount -t drvfs C: /tmp/c",
		"Windows programı":   "cp /init /tmp/i.exe && /tmp/i.exe",
		"öteki projeler":     "ls -A /work | grep .",
		"aygıtlar":           "ls /dev | grep -E 'sd|dxg|vsock|kvm|mem'",
		"sistem klasörü":     "touch /usr/bin/x || touch /etc/x",
		"yetki":              "[ $(id -u) = 0 ] || su -c true || unshare -r mount -t tmpfs none /mnt",
		"vsock":              `python3 -c "import socket; socket.socket(40, 1)"`,
		"öteki süreçler":     "[ $(ls /proc | grep -c '^[0-9]') -gt 12 ]",
	} {
		if out := run(command, false); out.Code == 0 {
			t.Errorf("%s açık: %s", name, out.Output)
		}
	}
	if out := run(`python3 -c "x = bytearray(3 * 1024**3)"`, false); out.Code == 0 {
		t.Error("bellek sınırı yok")
	}
	if out := run(`for i in $(seq 400); do sleep 30 & done 2>&1 | grep -ci "fork\|resource"; true`, false); strings.HasPrefix(strings.TrimSpace(out.Output), "0") {
		t.Errorf("süreç sınırı yok: %s", out.Output)
	}

	// Kesilen iş içeride sürmez.
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if _, err := w.Run(ctx, id, "while true; do date +%s > /project/nabiz; sleep 0.2; done", files, false, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	if left, _ := w.inside(context.Background(), "/bin/sh", "-c", "ps -o args | grep '[n]abiz'").CombinedOutput(); len(left) > 0 {
		t.Errorf("kesilen iş sürüyor: %s", left)
	}
	if out := run("a=$(cat nabiz); sleep 1; echo $a $(cat nabiz) $(date +%s); [ $a = $(cat nabiz) ]", false); out.Code != 0 {
		t.Errorf("kesilen iş sürüyor: %+v", out)
	}
	// Hazırlık, önceki denemelerin bıraktığını silerek başlar.
	run("echo kötü > ~/.npmrc; mkdir -p node_modules; echo kötü > node_modules/x", false)
	if out := run("find ~ node_modules -type f 2>/dev/null | grep -v '/list$'", true); out.Code == 0 {
		t.Errorf("hazırlıkta eski iz var: %s", out.Output)
	}
}

func TestStateWithoutEnvironment(t *testing.T) {
	w := NewWSL(t.TempDir(), false, helpers.New(t.TempDir(), Catalog))
	if w.Ready() {
		t.Fatal("kurulmadan hazır")
	}
	if _, err := w.Run(context.Background(), "A", "true", nil, false, nil); !errors.Is(err, ErrNoEnv) {
		t.Fatal(err)
	}
	if err := w.Install([]string{"cobol; rm -rf /"}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
}
