// Package helpers ses ve görsel gibi işlerin yardımcı programlarını kurar ve çalıştırır (ADR-0024).
package helpers

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

var ErrChecksum = errors.New("inen dosyanın özeti tutmuyor")

// File indirilecek dosyadır; özeti baştan bellidir, tutmayan kurulmaz.
type File struct {
	Name    string // arşivse boş
	URL     string
	SHA256  string
	Size    int64
	Archive bool // zip ya da tar.bz2; klasörün içine açılır
}

type Item struct {
	ID    string
	Kind  string
	Files []File
}

func (i Item) Size() (n int64) {
	for _, f := range i.Files {
		n += f.Size
	}
	return n
}

type Installer struct {
	dir    string
	items  []Item
	client *http.Client
}

func New(dir string, items []Item) *Installer {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &Installer{dir: dir, items: items, client: &http.Client{Transport: transport}}
}

func (in *Installer) Dir() string   { return in.dir }
func (in *Installer) Items() []Item { return in.items }

func (in *Installer) Installed(id string) bool {
	_, ok := in.item(id)
	info, err := os.Stat(filepath.Join(in.dir, id))
	return ok && err == nil && info.IsDir()
}

func (in *Installer) item(id string) (Item, bool) {
	for _, it := range in.items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// Find kurulu parçanın içindeki dosyanın yolunu döner.
func (in *Installer) Find(id, name string) (string, error) {
	var found string
	err := filepath.WalkDir(filepath.Join(in.dir, id), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == name {
			found = path
			return fs.SkipAll
		}
		return err
	})
	if err == nil && found == "" {
		err = fs.ErrNotExist
	}
	return found, err
}

func (in *Installer) Remove(id string) error {
	if _, ok := in.item(id); !ok {
		return engine.ErrModelNotFound
	}
	return os.RemoveAll(filepath.Join(in.dir, id))
}

// Pull parçayı indirir, özetini denetler, sonra yerine koyar. Yarıda kesilen dosya sonraki denemede kaldığı yerden sürer.
func (in *Installer) Pull(ctx context.Context, id string, onProgress func(engine.PullProgress)) error {
	it, ok := in.item(id)
	if !ok {
		return engine.ErrModelNotFound
	}
	part := filepath.Join(in.dir, id+".part")
	if err := os.MkdirAll(part, 0o700); err != nil {
		return err
	}
	for i, f := range it.Files {
		name := f.Name
		if f.Archive {
			name = fmt.Sprintf("archive-%d", i)
		}
		path := filepath.Join(part, name)
		if err := in.fetch(ctx, f, path, func(done, total int64) {
			onProgress(engine.PullProgress{Digest: f.SHA256, Total: total, Completed: done})
		}); err != nil {
			return err
		}
		if f.Archive {
			unpack := unzip
			if strings.HasSuffix(f.URL, ".tar.bz2") {
				unpack = untar
			}
			if err := unpack(path, part); err != nil {
				return err
			}
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	final := filepath.Join(in.dir, id)
	if err := os.RemoveAll(final); err != nil {
		return err
	}
	return os.Rename(part, final)
}

func (in *Installer) fetch(ctx context.Context, f File, path string, progress func(done, total int64)) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	hash := sha256.New()
	done, err := io.Copy(hash, out) // önceki denemeden kalan
	if err != nil {
		return err
	}
	if f.Size == 0 || done < f.Size {
		if done, err = in.download(ctx, f, out, hash, done, progress); err != nil {
			return err
		}
	}
	if hex.EncodeToString(hash.Sum(nil)) != f.SHA256 {
		out.Close()
		return errors.Join(ErrChecksum, os.Remove(path))
	}
	progress(done, done)
	return nil
}

func (in *Installer) download(ctx context.Context, f File, out *os.File, hash io.Writer, done int64, progress func(done, total int64)) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return done, err
	}
	if done > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", done))
	}
	resp, err := in.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		return done, fmt.Errorf("%w: %v", ErrSource, err)
	}
	defer resp.Body.Close()
	switch {
	case done > 0 && resp.StatusCode == http.StatusOK: // kaynak kaldığı yerden sürdüremiyor
		return done, errors.Join(ErrSource, out.Truncate(0))
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent:
		return done, fmt.Errorf("%w: %s", ErrSource, resp.Status)
	}
	total := done + resp.ContentLength
	if f.Size > 0 {
		total = f.Size
	}
	progress(done, total)
	buf, shown := make([]byte, 256<<10), time.Now()
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if done += int64(n); f.Size > 0 && done > f.Size {
				return done, errors.Join(ErrChecksum, out.Truncate(0))
			}
			_, _ = hash.Write(buf[:n])
			if _, err := out.Write(buf[:n]); err != nil {
				return done, err
			}
			if time.Since(shown) > 200*time.Millisecond {
				shown = time.Now()
				progress(done, total)
			}
		}
		if errors.Is(err, io.EOF) {
			return done, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return done, ctx.Err()
			}
			return done, fmt.Errorf("%w: %v", ErrSource, err)
		}
	}
}

var ErrSource = errors.New("indirme kaynağına ulaşılamadı")

func unzip(path, dir string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	root, err := os.OpenRoot(dir) // dışarı çıkan yol açılmaz
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range z.File {
		name := filepath.FromSlash(f.Name)
		if f.FileInfo().IsDir() {
			if err := root.MkdirAll(name, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := extract(root, f, name); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

func untar(path, dir string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for r := tar.NewReader(bzip2.NewReader(file)); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg { // klasörler dosyayla açılır, bağlantılar alınmaz
			continue
		}
		if err := write(root, filepath.FromSlash(h.Name), r); err != nil {
			return fmt.Errorf("%s: %w", h.Name, err)
		}
	}
}

func extract(root *os.Root, f *zip.File, name string) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	return write(root, name, src)
}

func write(root *os.Root, name string, src io.Reader) error {
	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	return errors.Join(err, out.Close())
}
