package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxFiles = 5000
	maxFile  = 5 << 20
	maxTotal = 100 << 20
)

var (
	ErrTooBig   = errors.New("proje klasörü çok büyük")
	ErrConflict = errors.New("asıl dosya ya da öneri bu arada değişti")
	ErrPath     = errors.New("böyle bir yol yok ya da kullanılamaz")
)

var skippedDirs = []string{".git", ".hg", ".svn", "node_modules", "vendor", ".venv", "venv", "__pycache__", ".pytest_cache", ".gradle", ".dart_tool", ".idea", ".vs", "target", "dist", ".next", "coverage"}

// skipped kopyalanmayan yolları bilir: bağımlılıklar, derleme çıktıları ve sır taşıyan dosyalar.
func skipped(name string, dir bool) bool {
	name = strings.ToLower(name)
	if dir {
		return slices.Contains(skippedDirs, name)
	}
	if strings.HasPrefix(name, ".env") {
		return !strings.HasSuffix(name, ".example") && !strings.HasSuffix(name, ".sample")
	}
	switch path.Ext(name) {
	case ".pem", ".key", ".pfx", ".p12", ".jks", ".keystore", ".kdbx":
		return true
	}
	return strings.HasPrefix(name, "id_rsa") || strings.HasPrefix(name, "id_ed25519") || name == "credentials.json" || name == ".npmrc" || name == ".netrc" || name == ".git-credentials"
}

// hidden yolun herhangi bir parçasının kopyalanmayanlardan olduğunu söyler.
func hidden(name string) bool {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		if skipped(p, i < len(parts)-1) {
			return true
		}
	}
	return false
}

// clean modelin ya da ortamın verdiği yolu klasör içi düz bir yola çevirir.
func clean(name string) (string, error) {
	name = path.Clean(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	name = strings.TrimPrefix(name, "./")
	for part := range strings.SplitSeq(name, "/") {
		// Windows sondaki nokta ve boşluğu yutar, GIT~1 gibi kısa adları da asıl klasöre götürür.
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || strings.Contains(part, "~") {
			return "", ErrPath
		}
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) || name == "." || strings.ContainsAny(name, ":\x00") || hidden(name) {
		return "", ErrPath
	}
	return name, nil
}

// list klasördeki dosyaların göreli yollarını verir; bağlantıları izlemez.
func list(root *os.Root) (names []string, left int, err error) {
	total := int64(0)
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			if name == "." {
				return err
			}
			left++
			return nil
		}
		if name == "." {
			return nil
		}
		if d.IsDir() {
			if skipped(d.Name(), true) {
				left++
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || !d.Type().IsRegular() || skipped(d.Name(), false) || info.Size() > maxFile {
			left++
			return nil
		}
		if names, total = append(names, name), total+info.Size(); len(names) > maxFiles || total > maxTotal {
			return ErrTooBig
		}
		return nil
	})
	return names, left, err
}

func copyFile(from, to *os.Root, name string) error {
	data, err := from.ReadFile(name)
	if err != nil {
		return err
	}
	return put(to, name, data)
}

func put(root *os.Root, name string, data []byte) error {
	if dir := path.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return root.WriteFile(name, data, 0o644)
}

// Change kopyada değişen bir dosyadır.
type Change struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"` // added, changed, deleted
	Hash    string `json:"hash"` // önerilen içeriğin özeti; onay bununla gider
	Binary  bool   `json:"binary,omitempty"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Lines   []Line `json:"lines,omitempty"`
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// read olmayan dosya için nil döner.
func read(root *os.Root, name string) ([]byte, error) {
	data, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if data == nil && err == nil {
		data = []byte{}
	}
	return data, err
}

// changes iki kopyanın farkını yola göre sıralı verir.
func changes(base, work *os.Root) ([]Change, error) {
	names := map[string]bool{}
	for _, root := range []*os.Root{base, work} {
		found, _, err := list(root)
		if err != nil {
			return nil, err
		}
		for _, n := range found {
			names[n] = true
		}
	}
	out := []Change{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		before, err := read(base, name)
		if err != nil {
			return nil, err
		}
		after, err := read(work, name)
		if err != nil {
			return nil, err
		}
		if (before == nil) == (after == nil) && bytes.Equal(before, after) {
			continue
		}
		c := Change{Path: name, Kind: "changed", Hash: digest(after)}
		if before == nil {
			c.Kind = "added"
		} else if after == nil {
			c.Kind = "deleted"
		}
		if c.Binary = !text(before) || !text(after); !c.Binary {
			c.Lines, c.Added, c.Removed = diff(string(before), string(after))
		}
		out = append(out, c)
	}
	return out, nil
}

func text(data []byte) bool { return utf8.Valid(data) && !bytes.Contains(data, []byte{0}) }
