package desktop

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	appName      = "local-ai-hub"
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey  = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall`
)

// Startup giriş yapılınca başlamayı kullanıcının kendi kaydında tutar; yönetici izni gerekmez.
type Startup struct{ Name string }

func (s Startup) name() string {
	if s.Name == "" {
		return appName
	}
	return s.Name
}

// Enabled Görev Yöneticisi'nden kapatılmış kaydı da kapalı sayar.
func (s Startup) Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	if _, _, err := k.GetStringValue(s.name()); err != nil {
		return false
	}
	a, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer a.Close()
	v, _, err := a.GetBinaryValue(s.name())
	return err != nil || len(v) == 0 || v[0]&1 == 0
}

func (s Startup) Enable(command string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := s.forget(approvedKey); err != nil {
		return err
	}
	return k.SetStringValue(s.name(), command)
}

func (s Startup) Disable() error { return errors.Join(s.forget(runKey), s.forget(approvedKey)) }

func (s Startup) forget(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(s.name()); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// CommandLine programı ve girdilerini Windows'un ayırabileceği tek satıra yazar.
func CommandLine(exe string, args ...string) string {
	return windows.ComposeCommandLine(append([]string{exe}, args...))
}

func hidden(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

func system(name string) string {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return name
	}
	return filepath.Join(dir, name)
}

func run(cmd *exec.Cmd) error {
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(cmd.Path), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Görev, giriş yapılmadan da açılışta çalışır. Kurmak ve silmek yönetici izni ister, çalışması istemez.
func BootTaskExists() bool {
	return hidden(system("schtasks.exe"), "/query", "/tn", appName).Run() == nil
}

// BootTask görevin tanımıdır. S4U: parola saklanmaz, görev kullanıcının kendi yetkisiyle çalışır.
func BootTask(sid, exe string, args []string) (string, error) {
	var text [3]bytes.Buffer
	for i, s := range []string{sid, exe, strings.TrimSpace(windows.ComposeCommandLine(args))} {
		if err := xml.EscapeText(&text[i], []byte(s)); err != nil {
			return "", err
		}
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Yerel asistan: giriş yapılmadan önce çalışır, giriş yapılınca yerini tepsi programına bırakır.</Description></RegistrationInfo>
  <Triggers><BootTrigger><Enabled>true</Enabled></BootTrigger></Triggers>
  <Principals><Principal id="user"><UserId>` + text[0].String() + `</UserId><LogonType>S4U</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
  </Settings>
  <Actions Context="user"><Exec><Command>` + text[1].String() + `</Command><Arguments>` + text[2].String() + `</Arguments></Exec></Actions>
</Task>
`, nil
}

func AddBootTask(sid, exe string, args []string) error {
	text, err := BootTask(sid, exe, args)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", appName+"-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	raw := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(text)) {
		raw = binary.LittleEndian.AppendUint16(raw, u)
	}
	_, err = f.Write(raw)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return run(hidden(system("schtasks.exe"), "/create", "/f", "/tn", appName, "/xml", f.Name()))
}

func RemoveBootTask() error {
	return run(hidden(system("schtasks.exe"), "/delete", "/f", "/tn", appName))
}

// UserSID görevi hangi kullanıcının çalıştıracağını verir.
func UserSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}
