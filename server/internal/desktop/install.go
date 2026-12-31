package desktop

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

//go:embed icon.png
var Icon []byte

const (
	ServiceExe = "local-ai-hub.exe"
	TrayExe    = "local-ai-hub-tray.exe"
	iconFile   = "local-ai-hub.ico"
	title      = "Yerel asistan"
)

// Install kurulumun yerleri ve seçenekleridir. Name yalnızca denemede değişir.
type Install struct {
	Name    string
	Dir     string
	Menu    string // Başlat menüsündeki klasör
	Version string
	Addr    string
	Args    []string // tepsi programına her açılışta verilecek girdiler
}

// Default yönetici izni istemeyen, kullanıcıya özel yerleri verir.
func Default() (Install, error) {
	local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if local == "" || roaming == "" {
		return Install{}, errors.New("kullanıcı klasörleri bulunamadı")
	}
	return Install{Name: appName, Dir: filepath.Join(local, "Programs", appName),
		Menu: filepath.Join(roaming, `Microsoft\Windows\Start Menu\Programs`), Addr: "127.0.0.1:7410"}, nil
}

func (x Install) tray() string { return filepath.Join(x.Dir, TrayExe) }

// Kısayolun adı, elle açılan servis için konmuş "Yerel asistan" kısayolununkinden ayrıdır; kaldırırken onu silmesin.
func (x Install) shortcut() string { return filepath.Join(x.Menu, appName+".lnk") }
func (x Install) record() string   { return uninstallKey + `\` + x.Name }

// Background girişte çalışacak komuttur.
func (x Install) Background() string {
	return CommandLine(x.tray(), append([]string{"-background"}, x.Args...)...)
}

func (x Install) installed() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, x.record(), registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// Stop çalışan tepsi programını ve servisi kapatıp bitmelerini bekler.
func (x Install) Stop(limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		tray, service := Signal(x.Addr, CloseTray), Signal(x.Addr, StopService)
		if !tray && !service {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("çalışan asistan kapanmadı")
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// Apply dosyaları yerleştirir ve kayıtları yazar. Üzerine kurulurken açılışta başlama seçimi korunur.
func (x Install) Apply(files map[string][]byte) error {
	again := x.installed()
	if err := os.MkdirAll(x.Dir, 0o755); err != nil {
		return err
	}
	total := 0
	for name, body := range files {
		total += len(body)
		if err := replace(filepath.Join(x.Dir, name), body); err != nil {
			return fmt.Errorf("%s yazılamadı: %w", name, err)
		}
	}
	if err := replace(filepath.Join(x.Dir, iconFile), ico(Icon)); err != nil {
		return err
	}
	if err := x.link(); err != nil {
		return fmt.Errorf("kısayol yazılamadı: %w", err)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, x.record(), registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	remove := CommandLine(x.tray(), append([]string{"-uninstall"}, x.Args...)...)
	for name, value := range map[string]string{"DisplayName": title + " (" + appName + ")", "DisplayVersion": x.Version, "Publisher": appName,
		"InstallLocation": x.Dir, "DisplayIcon": filepath.Join(x.Dir, iconFile), "UninstallString": remove, "QuietUninstallString": remove + " -quiet"} {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for name, value := range map[string]uint32{"EstimatedSize": uint32(total / 1024), "NoModify": 1, "NoRepair": 1} {
		if err := k.SetDWordValue(name, value); err != nil {
			return err
		}
	}
	if start := (Startup{x.Name}); !again || start.Enabled() {
		return start.Enable(x.Background())
	}
	return nil
}

// Remove kurulumun koyduğu dosyaları ve kayıtları siler; sohbetlerin durduğu veri klasörüne dokunmaz.
func (x Install) Remove() error {
	errs := []error{Startup{x.Name}.Disable(), gone(os.Remove(x.shortcut()))}
	for _, name := range []string{ServiceExe, TrayExe, iconFile} {
		errs = append(errs, gone(retry(func() error { return os.Remove(filepath.Join(x.Dir, name)) })))
	}
	_ = os.Remove(x.Dir) // içinde başka dosya varsa klasör kalır
	if err := errors.Join(errs...); err != nil {
		return err // kayıt kalsın ki kaldırma yeniden denenebilsin
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, x.record()); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func gone(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// retry yeni kapanan programın dosyasının bırakılmasını bekler.
func retry(fn func() error) (err error) {
	for range 20 {
		if err = fn(); err == nil || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// replace yarım yazılmış program bırakmaz.
func replace(path string, body []byte) error {
	if err := os.WriteFile(path+".new", body, 0o755); err != nil {
		return err
	}
	if err := retry(func() error { return os.Rename(path+".new", path) }); err != nil {
		_ = os.Remove(path + ".new")
		return err
	}
	return nil
}

// link kısayolu Windows'un kendi betik nesnesiyle yazar. Değerler ortamdan geçer; yoldaki tırnak betiği bozamaz.
func (x Install) link() error {
	cmd := hidden(filepath.Join(system(`WindowsPowerShell\v1.0`), "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference='Stop'; $s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:HUB_LINK); $s.TargetPath=$env:HUB_TARGET; $s.Arguments=$env:HUB_ARGS; $s.WorkingDirectory=$env:HUB_DIR; $s.IconLocation=$env:HUB_ICON; $s.Save()`)
	args := ""
	if len(x.Args) > 0 {
		args = CommandLine(x.Args[0], x.Args[1:]...)
	}
	cmd.Env = append(os.Environ(), "HUB_LINK="+x.shortcut(), "HUB_TARGET="+x.tray(), "HUB_ARGS="+args, "HUB_DIR="+x.Dir, "HUB_ICON="+filepath.Join(x.Dir, iconFile))
	return run(cmd)
}

// ico PNG'yi Windows simge dosyasına sarar.
func ico(png []byte) []byte {
	le := binary.LittleEndian
	out := le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), 1), 1)
	out = append(out, 192, 192, 0, 0)
	out = le.AppendUint16(le.AppendUint16(out, 1), 32)
	out = le.AppendUint32(le.AppendUint32(out, uint32(len(png))), 22)
	return append(out, png...)
}

// DataNote kaldırma sonunda verinin yerini söyler.
func DataNote() string {
	return "Sohbetlerin ve ayarların silinmedi: " + filepath.Join(strings.TrimRight(os.Getenv("LOCALAPPDATA"), `\`), appName)
}
