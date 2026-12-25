package workspace

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
)

//go:embed hub-run.sh
var runScript []byte

//go:embed hub-inside.sh
var insideScript []byte

const (
	rootfs     = "alpine-minirootfs"
	envVersion = "1" // betikler ya da kök dosya değişince artar
	keepOutput = 64 << 10
	setupLimit = 20 * time.Minute
)

// Catalog kapalı ortamın kök dosyasıdır.
var Catalog = []helpers.Item{{ID: rootfs, Kind: "workspace", Files: []helpers.File{{
	Name: "rootfs.tar.gz", URL: "https://dl-cdn.alpinelinux.org/alpine/v3.25/releases/x86_64/alpine-minirootfs-3.25.1-x86_64.tar.gz",
	SHA256: "b1382140c8e6c1b83d2aa7a1e2f1ea96d049110e9e75f79ea64af63ec0fa5a53", Size: 3722961,
}}}}

// Languages ortama kurulabilecek dillerdir.
var Languages = map[string]string{
	"python": "python3 py3-pip py3-pytest",
	"node":   "nodejs npm",
	"go":     "go",
	"php":    "php85 php85-phar php85-mbstring php85-openssl php85-curl php85-dom php85-xml php85-xmlwriter php85-xmlreader php85-simplexml php85-tokenizer php85-ctype php85-fileinfo php85-session php85-iconv php85-pdo_sqlite php85-sqlite3 composer",
}

// EnvState ortamın arayüzde görünen durumudur.
type EnvState struct {
	Status    string   `json:"status"` // no_wsl, missing, installing, ready, failed
	Error     string   `json:"error,omitempty"`
	Languages []string `json:"languages"` // kurulu
}

// WSL kapalı ortamı kullanıcının dağıtımlarından ayrı bir WSL2 dağıtımında tutar.
type WSL struct {
	name, dir string
	installer *helpers.Installer
	mu        sync.Mutex
	state     EnvState
	turn      chan struct{} // aynı anda tek komut
	ctx       context.Context
	stop      context.CancelFunc
	wg        sync.WaitGroup
}

// NewWSL own doğruysa dağıtım local-ai-hub adını alır; başka veri klasörleri kendi adını kullanır.
func NewWSL(dir string, own bool, in *helpers.Installer) *WSL {
	name := "local-ai-hub"
	if !own {
		sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dir))))
		name += "-" + hex.EncodeToString(sum[:4])
	}
	ctx, stop := context.WithCancel(context.Background())
	w := &WSL{name: name, dir: dir, installer: in, turn: make(chan struct{}, 1), ctx: ctx, stop: stop}
	w.state = EnvState{Status: "missing", Languages: []string{}}
	if raw, err := os.ReadFile(w.marker()); err == nil {
		if version, langs, _ := strings.Cut(string(raw), " "); version == envVersion {
			w.state = EnvState{Status: "ready", Languages: strings.Fields(langs)}
		}
	}
	return w
}

func (w *WSL) marker() string { return filepath.Join(w.dir, "ready") }

func (w *WSL) Shutdown() { w.stop(); w.wg.Wait() }

func (w *WSL) State() EnvState {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state.Status == "missing" {
		if _, err := exec.LookPath("wsl.exe"); err != nil {
			return EnvState{Status: "no_wsl", Languages: []string{}}
		}
	}
	return w.state
}

func (w *WSL) Ready() bool { return w.State().Status == "ready" }

func (w *WSL) set(s EnvState) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.state = s
}

// command wsl.exe'yi penceresiz hazırlar.
func command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "wsl.exe", args...)
	cmd.Env = append(os.Environ(), "WSL_UTF8=1", "WSLENV=")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.WaitDelay = 10 * time.Second
	return cmd
}

func (w *WSL) inside(ctx context.Context, args ...string) *exec.Cmd {
	return command(ctx, append([]string{"-d", w.name, "-u", "root", "--cd", "/", "--exec"}, args...)...)
}

// Install ortamı arka planda kurar ya da dil ekler.
func (w *WSL) Install(languages []string) error {
	for _, l := range languages {
		if Languages[l] == "" {
			return ErrInput
		}
	}
	now := w.State()
	if now.Status == "installing" {
		return ErrBusy
	}
	if now.Status == "no_wsl" {
		return ErrNoEnv
	}
	w.set(EnvState{Status: "installing", Languages: now.Languages})
	w.wg.Go(func() {
		langs, err := w.install(w.ctx, append(slices.Clone(now.Languages), languages...))
		if err == nil {
			w.set(EnvState{Status: "ready", Languages: langs})
			return
		}
		slog.Error("kapalı ortam kurulamadı", "hata", err)
		w.set(EnvState{Status: "failed", Error: tail(err.Error(), 500), Languages: now.Languages})
	})
	return nil
}

func (w *WSL) install(ctx context.Context, languages []string) ([]string, error) {
	slices.Sort(languages)
	languages = slices.Compact(languages)
	if err := os.MkdirAll(w.dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Remove(w.marker()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	disk := filepath.Join(w.dir, "disk")
	if _, err := os.Stat(filepath.Join(disk, "ext4.vhdx")); err != nil {
		if !w.installer.Installed(rootfs) {
			if err := w.installer.Pull(ctx, rootfs, func(engine.PullProgress) {}); err != nil {
				return nil, err
			}
		}
		tarball, err := w.installer.Find(rootfs, "rootfs.tar.gz")
		if err != nil {
			return nil, err
		}
		if out, err := command(ctx, "--import", w.name, disk, tarball, "--version", "2").CombinedOutput(); err != nil {
			return nil, fmt.Errorf("WSL dağıtımı açılamadı: %w: %s", err, out)
		}
	}
	packages := "util-linux-misc setpriv coreutils findutils tar git bash iproute2-minimal"
	for _, l := range languages {
		packages += " " + Languages[l]
	}
	script := "set -e\numask 022\n" + place("/etc/wsl.conf", []byte("[automount]\nenabled=false\nmountFsTab=false\n[interop]\nenabled=false\nappendWindowsPath=false\n"), "644") +
		place("/usr/local/bin/hub-run", runScript, "755") + place("/usr/local/bin/hub-inside", insideScript, "755") + place("/usr/local/lib/hub.bpf", filter(), "644") +
		"id hub >/dev/null 2>&1 || adduser -D -H -u 1000 hub\nmkdir -p /work\nchmod 711 /work\napk add --no-progress " + packages + "\n[ -e /usr/bin/php ] || [ ! -e /usr/bin/php85 ] || ln -s php85 /usr/bin/php\n"
	cmd := w.inside(ctx, "/bin/sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("kurulum betiği: %w: %s", err, tail(string(out), 400))
	}
	// Ayar yeniden açılışta geçerli olur; yalnızca bu dağıtım kapatılır.
	if out, err := command(ctx, "--terminate", w.name).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ortam yeniden açılamadı: %w: %s", err, out)
	}
	if out, err := w.inside(ctx, "/bin/sh", "-c", "! ls -A /mnt/c 2>/dev/null | grep -q .").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("Windows diskleri kapatılamadı: %w: %s", err, out)
	}
	return languages, os.WriteFile(w.marker(), []byte(envVersion+" "+strings.Join(languages, " ")), 0o600)
}

func place(path string, data []byte, mode string) string {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	return fmt.Sprintf("mkdir -p $(dirname %[1]s)\nbase64 -d > %[1]s <<'B'\n%[2]s\nB\nchmod %[3]s %[1]s\n", path, base64.StdEncoding.EncodeToString(data), mode)
}

// filter ağ ad alanının ayırmadığı yolları kapatan seccomp süzgecidir: AF_VSOCK (Windows'a gider) ve io_uring.
func filter() []byte {
	const (
		load, jumpEq, jumpGe, ret = 0x20, 0x15, 0x35, 0x06
		x86_64                    = 0xc000003e
		allow, deny               = 0x7fff0000, 0x00050001 // EPERM
	)
	type op struct {
		Code   uint16
		Jt, Jf uint8
		K      uint32
	}
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, []op{ // bellek tamponuna yazmak hata vermez
		{load, 0, 0, 4},         // mimari
		{jumpEq, 0, 8, x86_64},  // başka mimari: ret deny
		{load, 0, 0, 0},         // çağrı numarası
		{jumpGe, 6, 0, 1 << 30}, // x32 çağrıları
		{jumpEq, 5, 0, 425},     // io_uring_setup
		{jumpEq, 1, 0, 41},      // socket
		{jumpEq, 0, 2, 53},      // socketpair
		{load, 0, 0, 16},        // ilk girdi: adres ailesi
		{jumpEq, 1, 0, 40},      // AF_VSOCK
		{ret, 0, 0, allow},
		{ret, 0, 0, deny},
	})
	return b.Bytes()
}

// last çıktının sonunu saklar.
type last struct{ kept []byte }

func (l *last) Write(p []byte) (int, error) {
	if l.kept = append(l.kept, p...); len(l.kept) > 2*keepOutput {
		l.kept = append(l.kept[:0], l.kept[len(l.kept)-keepOutput:]...)
	}
	return len(p), nil
}

// Run dosyaları ortama koyar, komutu çalıştırır ve back doluysa değişenleri geri verir.
func (w *WSL) Run(ctx context.Context, id, line string, files *os.Root, network bool, back func(string, []byte) error) (out Outcome, err error) {
	if !w.Ready() {
		return out, ErrNoEnv
	}
	select {
	case w.turn <- struct{}{}:
		defer func() { <-w.turn }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	pushed, err := w.push(ctx, id, files, network)
	if err != nil {
		return out, err
	}
	mode, limit := "closed", testLimit
	if network {
		mode, limit = "open", setupLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit+30*time.Second)
	defer cancel()
	cmd := w.inside(ctx, "/usr/local/bin/hub-run", mode, id, fmt.Sprint(int(limit.Seconds())), line)
	hold, err := cmd.StdinPipe() // açık kaldıkça iş sürer
	if err != nil {
		return out, err
	}
	defer hold.Close()
	cmd.Cancel = hold.Close // wsl.exe öldürülürse içerideki iş sürer; girdisi biterse hub-run işi öldürür
	var said last
	cmd.Stdout, cmd.Stderr = &said, &said
	err = cmd.Run()
	out.Output = strings.ToValidUTF8(string(said.kept), "")
	var exit *exec.ExitError
	if ctx.Err() != nil {
		return out, ctx.Err()
	} else if errors.As(err, &exit) {
		out.Code = exit.ExitCode()
	} else if err != nil {
		return out, err
	}
	switch out.Code {
	case 124, 137:
		out.Output += "\nKomut süre ya da bellek sınırına takıldı ve durduruldu."
	}
	if back == nil {
		return out, nil
	}
	return out, w.pull(ctx, id, files, pushed, back)
}

const (
	unpack = `[ ! -f ~/list ] || xargs -0 rm -f -- < ~/list; tar -xf - && mv .hub-list ~/list`
	wipe   = `find /project /home/hub -mindepth 1 -delete; `
	pack   = `export GIT_DIR=$HOME/git GIT_WORK_TREE=/project; [ -d $GIT_DIR ] || git init -q; ` +
		`{ cat ~/list; git ls-files -o --exclude-standard -z %s; } | sort -zu | while IFS= read -r -d "" f; do [ -f "$f" ] && [ ! -L "$f" ] && printf "%%s\0" "$f"; done | tar --null --no-recursion -T - -cf -`
)

// push dosyaları ortama koyar. fresh ortamdaki eski kopyayı ve ev klasörünü siler: ağ açılmadan önce modelin izi kalmaz.
func (w *WSL) push(ctx context.Context, id string, files *os.Root, fresh bool) (names []string, err error) {
	if names, _, err = list(files); err != nil {
		return nil, err
	}
	script := unpack
	if fresh {
		script = wipe + unpack
	}
	cmd := w.inside(ctx, "/usr/local/bin/hub-run", "stdin", id, "120", script)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	var said last
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	err = errors.Join(send(in, files, names), in.Close())
	if wait := cmd.Wait(); wait != nil {
		return nil, fmt.Errorf("dosyalar ortama kopyalanamadı: %w: %s", wait, said.kept)
	}
	return names, err
}

func send(to io.Writer, files *os.Root, names []string) error {
	t := tar.NewWriter(to)
	add := func(name string, data []byte, at time.Time) error {
		mode := int64(0o644)
		if bytes.HasPrefix(data, []byte("#!")) {
			mode = 0o755 // Windows çalıştırma iznini tutmaz
		}
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data)), ModTime: at, Format: tar.FormatPAX}); err != nil {
			return err
		}
		_, err := t.Write(data)
		return err
	}
	for _, name := range names {
		info, err := files.Stat(name)
		if err != nil {
			return err
		}
		data, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		if err := add(name, data, info.ModTime().Truncate(time.Second)); err != nil {
			return err
		}
	}
	if err := add(".hub-list", []byte(strings.Join(append(slices.Clone(names), ""), "\x00")), time.Now()); err != nil {
		return err
	}
	return t.Close()
}

// pull komuttan sonra değişen, eklenen ve silinen dosyaları back'e verir. Ortamdan gelen yollara güvenilmez; back denetler.
func (w *WSL) pull(ctx context.Context, id string, files *os.Root, pushed []string, back func(string, []byte) error) error {
	exclude := ""
	for _, d := range skippedDirs {
		exclude += " -x " + d + "/"
	}
	cmd := w.inside(ctx, "/usr/local/bin/hub-run", "stdin", id, "120", fmt.Sprintf(pack, exclude))
	cmd.Stdin = strings.NewReader("")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var said last
	cmd.Stderr = &said
	if err := cmd.Start(); err != nil {
		return err
	}
	seen, readErr := receive(io.LimitReader(stdout, 2*maxTotal), files, back)
	_, _ = io.Copy(io.Discard, stdout) // borusu dolup kilitlenmesin
	if err := cmd.Wait(); err != nil || readErr != nil {
		return fmt.Errorf("dosyalar geri alınamadı: %w: %s", errors.Join(err, readErr), said.kept)
	}
	for _, name := range pushed {
		if !seen[name] {
			if err := back(name, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func receive(from io.Reader, files *os.Root, back func(string, []byte) error) (map[string]bool, error) {
	seen := map[string]bool{}
	total := int64(0)
	t := tar.NewReader(from)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return seen, nil
		}
		if err != nil {
			return nil, err
		}
		seen[h.Name] = true
		if h.Typeflag != tar.TypeReg || h.Size > maxFile {
			continue
		}
		if total += h.Size; len(seen) > 2*maxFiles || total > maxTotal {
			return nil, ErrTooBig
		}
		data, err := io.ReadAll(t)
		if err != nil {
			return nil, err
		}
		name, err := clean(h.Name)
		if err != nil {
			continue
		}
		if old, err := read(files, name); err == nil && old != nil && bytes.Equal(old, data) {
			continue
		}
		if err := back(name, data); err != nil {
			return nil, err
		}
	}
}
