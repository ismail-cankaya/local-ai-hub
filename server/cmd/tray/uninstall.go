package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/desktop"
)

// remove programı kaldırır. Çalışan dosya kendini silemediği için iş geçici klasördeki kopyaya geçer.
func (o options) remove(exe string) error {
	if o.dir == "" {
		if !o.quiet && !desktop.Message("Yerel asistan kaldırılsın mı?\n\nSohbetlerin ve ayarların silinmez.", true) {
			return nil
		}
		body, err := os.ReadFile(exe)
		if err != nil {
			return err
		}
		f, err := os.CreateTemp("", "local-ai-hub-uninstall-*.exe")
		if err != nil {
			return err
		}
		_, err = f.Write(body)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		args := slices.Concat([]string{"-uninstall", "-dir", filepath.Dir(exe)}, o.service)
		if o.quiet {
			args = append(args, "-quiet")
		}
		cmd := exec.Command(f.Name(), args...)
		cmd.Dir = os.TempDir() // kurulum klasörü boşken silinebilsin
		return cmd.Start()
	}
	x, err := desktop.Default()
	if err != nil {
		return err
	}
	x.Dir, x.Addr = o.dir, o.cfg.Addr
	if err := x.Stop(time.Minute); err != nil {
		return err
	}
	if desktop.BootTaskExists() {
		if o.quiet {
			return errors.New("girişten önce çalışma görevi duruyor; önce tepsiden kapat")
		}
		_ = elevateBoot(exe, false, nil)
		for range 30 {
			if !desktop.BootTaskExists() {
				break
			}
			time.Sleep(time.Second)
		}
		if desktop.BootTaskExists() {
			return errors.New("Girişten önce çalışma görevi silinemedi. Yönetici izni verip yeniden dene.")
		}
	}
	if err := x.Remove(); err != nil {
		return err
	}
	if !o.quiet {
		desktop.Message("Yerel asistan kaldırıldı.\n\n"+desktop.DataNote(), false)
	}
	return nil
}
