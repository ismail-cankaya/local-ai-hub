// tray servisi penceresiz çalıştırır ve bildirim alanında simgesini gösterir (ADR-0044).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/config"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/desktop"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
)

var version = "dev"

type options struct {
	background, boot, stop, uninstall, quiet bool
	bootTask, sid, dir                       string
	service                                  []string // servise ve sonraki açılışlara aynen geçen girdiler
	cfg                                      config.Config
}

func main() {
	o, err := parse(os.Args[1:])
	if err == nil {
		err = o.run()
	}
	if err != nil {
		if !o.quiet && !o.boot {
			desktop.Message(err.Error(), false)
		}
		os.Exit(1)
	}
}

func parse(args []string) (o options, err error) {
	fs := flag.NewFlagSet("local-ai-hub-tray", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.background, "background", false, "sayfayı açmadan başlar")
	fs.BoolVar(&o.boot, "boot", false, "giriş yapılmadan önce çalışır; simge göstermez")
	fs.BoolVar(&o.stop, "stop", false, "çalışan asistanı kapatır")
	fs.BoolVar(&o.uninstall, "uninstall", false, "programı kaldırır; veriye dokunmaz")
	fs.BoolVar(&o.quiet, "quiet", false, "soru sormaz")
	fs.StringVar(&o.bootTask, "boot-task", "", "on ya da off; yönetici izniyle çağrılır")
	fs.StringVar(&o.sid, "sid", "", "görevin kullanıcısı")
	fs.StringVar(&o.dir, "dir", "", "kaldırılacak klasör")
	addr, data := fs.String("addr", "", "servisin adresi"), fs.String("data", "", "veri klasörü")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	for _, x := range [][2]string{{"-addr", *addr}, {"-data", *data}} {
		if x[1] != "" {
			o.service = append(o.service, x[0], x[1])
		}
	}
	o.cfg, err = config.Parse(o.service)
	return o, err
}

func (o options) run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	switch {
	case o.bootTask == "on":
		if o.sid == "" {
			return errors.New("kullanıcı verilmedi")
		}
		return desktop.AddBootTask(o.sid, exe, append([]string{"-boot"}, o.service...))
	case o.bootTask == "off":
		return desktop.RemoveBootTask()
	case o.stop:
		return desktop.Install{Addr: o.cfg.Addr}.Stop(time.Minute)
	case o.uninstall:
		return o.remove(exe)
	case o.boot:
		return o.beforeLogin(exe)
	}
	return o.show(exe)
}

func (o options) supervisor(exe string, extra ...string) *desktop.Supervisor {
	return &desktop.Supervisor{Exe: filepath.Join(filepath.Dir(exe), desktop.ServiceExe), Addr: o.cfg.Addr,
		Args: slices.Concat(o.service, extra), Log: filepath.Join(o.cfg.DataDir, "logs", "hub.log")}
}

// beforeLogin girişten önceki görevdir. Ollama da kullanıcıyla açıldığı için kapalıysa onu da çalıştırır, ayarına dokunmaz.
func (o options) beforeLogin(exe string) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if u := strings.TrimPrefix(o.cfg.OllamaURL, "http://"); !listening(u) {
		if path, err := findOllama(); err == nil {
			cmd := exec.Command(path, "serve")
			group, err := helpers.Contain(cmd)
			if err != nil {
				return err
			}
			defer group.Close()
			if err := cmd.Start(); err == nil {
				_ = group.Add(cmd.Process.Pid)
			}
		}
	}
	return o.supervisor(exe, "-yield").Run(ctx)
}

func listening(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func findOllama() (string, error) {
	if path, err := exec.LookPath("ollama"); err == nil {
		return path, nil
	}
	path := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ollama", "ollama.exe")
	_, err := os.Stat(path)
	return path, err
}

func (o options) show(exe string) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	url := "http://" + o.cfg.Addr
	quit, first, err := desktop.Listen(ctx, o.cfg.Addr, desktop.CloseTray)
	if err != nil {
		return err
	}
	if !first { // simge zaten duruyor
		if !o.background {
			desktop.Signal(o.cfg.Addr, desktop.ShowPage)
		}
		return nil
	}
	shown, _, err := desktop.Listen(ctx, o.cfg.Addr, desktop.ShowPage)
	if err != nil {
		return err
	}

	a := &app{options: o, exe: exe, url: url}
	a.icon = &desktop.Tray{Tip: a.tip, Menu: a.menu, Open: a.open}
	go func() {
		for {
			select {
			case <-quit:
				a.close()
			case <-shown:
				a.open()
			case <-ctx.Done():
				return
			}
		}
	}()
	err = a.icon.Run(func() {
		a.start()
		if !o.background {
			go a.openWhenReady(ctx)
		}
	})
	a.halt()
	return err
}

type app struct {
	options
	exe, url string
	icon     *desktop.Tray

	mu      sync.Mutex
	current *desktop.Supervisor
	stop    context.CancelFunc
	ended   chan struct{}
}

func (a *app) start() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop != nil {
		select {
		case <-a.ended:
		default:
			return
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	s := a.supervisor(a.exe)
	s.Changed = func(x desktop.State) {
		a.icon.Refresh()
		if x == desktop.Failing {
			a.icon.Note("Servis açılamadı, yeniden deneniyor. Ayrıntı günlükte.")
		}
	}
	ended := make(chan struct{})
	a.current, a.stop, a.ended = s, stop, ended
	go func() {
		defer close(ended)
		_ = s.Run(ctx) // hata Failing durumuyla gösterildi
	}()
}

// halt yalnızca kendi açtığı servisi kapatır.
func (a *app) halt() {
	a.mu.Lock()
	stop, ended := a.stop, a.ended
	a.mu.Unlock()
	if stop != nil {
		stop()
		<-ended
	}
}

func (a *app) close() { a.icon.Close() }

func (a *app) state() desktop.State {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current == nil {
		return desktop.Starting
	}
	return a.current.State()
}

var stateText = map[desktop.State]string{desktop.Starting: "açılıyor", desktop.Running: "çalışıyor", desktop.Elsewhere: "başka bir pencerede çalışıyor",
	desktop.Stopped: "durdu", desktop.Failing: "açılamadı, yeniden deneniyor"}

func (a *app) tip() string { return "Yerel asistan: " + stateText[a.state()] }

func (a *app) open() {
	if err := desktop.Launch("open", a.url, ""); err != nil {
		a.icon.Note("Tarayıcı açılamadı: " + a.url)
	}
}

func (a *app) openWhenReady(ctx context.Context) {
	for range 60 {
		if desktop.Healthy(ctx, a.cfg.Addr) {
			a.open()
			return
		}
		time.Sleep(time.Second)
	}
	a.icon.Note("Servis cevap vermiyor. Ayrıntı günlükte.")
}

func (a *app) menu() []desktop.Item {
	login, boot := desktop.Startup{}, desktop.BootTaskExists()
	items := []desktop.Item{
		{Text: "Asistanı aç", Do: a.open},
		{Text: a.tip()},
		{},
		{Text: "Ekran kartını boşalt", Do: a.release},
	}
	if a.state() == desktop.Stopped {
		items = append(items, desktop.Item{Text: "Başlat", Do: a.start})
	} else if a.state() != desktop.Elsewhere {
		items = append(items, desktop.Item{Text: "Yeniden başlat", Do: func() { a.halt(); a.start() }})
	}
	return append(items,
		desktop.Item{Text: "Günlükleri aç", Do: func() { _ = desktop.Launch("open", filepath.Join(a.cfg.DataDir, "logs"), "") }},
		desktop.Item{},
		desktop.Item{Text: "Windows açılınca başlat", Checked: login.Enabled(), Do: func() { a.toggleLogin(login) }},
		desktop.Item{Text: "Giriş yapılmadan da çalış (yönetici izni ister)", Checked: boot, Do: func() { a.toggleBoot(boot) }},
		desktop.Item{},
		desktop.Item{Text: "Kapat (sürüm " + version + ")", Do: a.close})
}

func (a *app) toggleLogin(s desktop.Startup) {
	var err error
	if s.Enabled() {
		err = s.Disable()
	} else {
		err = s.Enable(desktop.Install{Dir: filepath.Dir(a.exe), Args: a.service}.Background())
	}
	if err != nil {
		a.icon.Note("Ayar değiştirilemedi: " + err.Error())
	}
}

func (a *app) toggleBoot(on bool) {
	if err := elevateBoot(a.exe, !on, a.service); err != nil {
		a.icon.Note("Yönetici izni verilmedi; ayar değişmedi.")
	}
}

// elevateBoot yalnızca görevi kuran ya da silen kısa süreci yönetici olarak açar.
func elevateBoot(exe string, on bool, service []string) error {
	args := []string{"-boot-task", "off"}
	if on {
		sid, err := desktop.UserSID()
		if err != nil {
			return err
		}
		args = append([]string{"-boot-task", "on", "-sid", sid}, service...)
	}
	return desktop.Launch("runas", exe, desktop.CommandLine(args[0], args[1:]...))
}

func (a *app) release() {
	text := "Ekran kartı boşaltıldı."
	switch code, err := post(a.url + "/api/v1/system/release-gpu"); {
	case err != nil:
		text = "Servise ulaşılamadı."
	case code == http.StatusConflict:
		text = "Şu anda bir cevap üretiliyor; bitince yeniden dene."
	case code != http.StatusOK:
		text = fmt.Sprintf("Ekran kartı boşaltılamadı (%d).", code)
	}
	a.icon.Note(text)
}

func post(url string) (int, error) {
	client := http.Client{Timeout: 30 * time.Second}
	resp, err := client.Post(url, "application/json", strings.NewReader("{}"))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
