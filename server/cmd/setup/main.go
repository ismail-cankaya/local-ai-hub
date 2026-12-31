// setup tek dosyalık kurulum programıdır: servisi ve tepsi programını kullanıcının klasörüne kurar (ADR-0044).
package main

import (
	"embed"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/config"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/desktop"
)

// Programları scripts/installer.ps1 koyar; depoda klasör boştur.
//
//go:embed all:payload
var payload embed.FS

var version = "dev"

func main() {
	quiet := flag.Bool("quiet", false, "soru sormaz, sayfayı açmaz")
	flag.CommandLine.SetOutput(io.Discard)
	if err := install(quiet); err != nil {
		if !*quiet {
			desktop.Message("Kurulum tamamlanamadı.\n\n"+err.Error(), false)
		}
		os.Exit(1)
	}
}

func install(quiet *bool) error {
	x, err := desktop.Default()
	if err != nil {
		return err
	}
	flag.StringVar(&x.Dir, "dir", x.Dir, "kurulacak klasör")
	addr, data := flag.String("addr", "", "servisin adresi"), flag.String("data", "", "veri klasörü")
	flag.Parse()
	for _, p := range [][2]string{{"-addr", *addr}, {"-data", *data}} {
		if p[1] != "" {
			x.Args = append(x.Args, p[0], p[1])
		}
	}
	cfg, err := config.Parse(x.Args)
	if err != nil {
		return err
	}
	x.Addr, x.Version = cfg.Addr, version
	if x.Dir, err = filepath.Abs(x.Dir); err != nil {
		return err
	}
	files := map[string][]byte{}
	for _, name := range []string{desktop.ServiceExe, desktop.TrayExe} {
		if files[name], err = payload.ReadFile("payload/" + name); err != nil {
			return errors.New("kurulum dosyası eksik derlenmiş")
		}
	}
	if !*quiet && !desktop.Message("Yerel asistan "+version+" kurulsun mu?\n\nYer: "+x.Dir+"\nWindows açılınca kendiliğinden başlar; tepsi simgesinden kapatılabilir. Yönetici izni gerekmez.", true) {
		return nil
	}
	if err := x.Stop(time.Minute); err != nil {
		return err
	}
	if err := x.Apply(files); err != nil {
		return err
	}
	args := x.Args
	if *quiet {
		args = append([]string{"-background"}, args...)
	}
	cmd := exec.Command(filepath.Join(x.Dir, desktop.TrayExe), args...)
	cmd.Dir = x.Dir
	return cmd.Start()
}
