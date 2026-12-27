package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
)

var ErrPrint = errors.New("PDF hazırlanamadı")

// Print sayfayı penceresiz tarayıcıyla PDF'ye yazdırır; her seferinde boş profil açılır, ağa çıkılmaz.
func (b *Browser) Print(ctx context.Context, page []byte) ([]byte, error) {
	b.printing.Lock()
	defer b.printing.Unlock()
	if b.path == "" {
		return nil, fmt.Errorf("%w: Chrome ya da Edge yok", ErrPrint)
	}
	if err := os.MkdirAll(b.opts.Dir, 0o700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(b.opts.Dir, "yazdir-")
	if err != nil {
		return nil, err
	}
	defer func() {
		for range 20 { // tarayıcının alt süreçleri dosyaları biraz geç bırakır
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	source, target := filepath.Join(dir, "sayfa.html"), filepath.Join(dir, "sayfa.pdf")
	if err := os.WriteFile(source, page, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := helpers.Run(exec.CommandContext(ctx, b.path, "--headless=new", "--user-data-dir="+filepath.Join(dir, "profil"),
		"--proxy-server=http://127.0.0.1:9", "--proxy-bypass-list=<-loopback>", "--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync", "--disable-background-networking", "--disable-component-update",
		"--no-pdf-header-footer", "--generate-pdf-document-outline", "--print-to-pdf="+target, "file:///"+strings.ReplaceAll(filepath.ToSlash(source), " ", "%20")))
	data, readErr := os.ReadFile(target)
	if err != nil || readErr != nil || len(data) == 0 {
		return nil, fmt.Errorf("%w: %v %s", ErrPrint, errors.Join(err, readErr), out)
	}
	return data, nil
}
