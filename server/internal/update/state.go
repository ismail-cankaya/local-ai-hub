package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

const maxAttempts = 2

// Failure geri alınan son güncellemedir.
type Failure struct {
	Version string `json:"version"`
	At      int64  `json:"at"`
}

// state hangi sürümün çalışacağını tutar; dosyası veri klasöründedir.
type state struct {
	Current  string            `json:"current,omitempty"` // boş: elle açılan program
	Previous string            `json:"previous,omitempty"`
	Trial    string            `json:"trial,omitempty"`
	Attempts int               `json:"attempts,omitempty"`
	Hashes   map[string]string `json:"hashes,omitempty"`
	Bad      []string          `json:"bad,omitempty"`
	Failed   *Failure          `json:"failed,omitempty"`
}

// Dir kurulu sürümlerin klasörüdür.
type Dir struct {
	path string
	mu   sync.Mutex
}

func NewDir(dataDir string) *Dir { return &Dir{path: filepath.Join(dataDir, "versions")} }

func (d *Dir) file(version, name string) string { return filepath.Join(d.path, version, name) }

func (d *Dir) read() (s state, err error) {
	raw, err := os.ReadFile(filepath.Join(d.path, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(raw, &s)
}

// change durumu okuyup değiştirir; yarım yazılmış dosya kalmaz.
func (d *Dir) change(edit func(*state)) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.read()
	if err != nil {
		return err
	}
	edit(&s)
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.path, 0o700); err != nil {
		return err
	}
	name := filepath.Join(d.path, "state.json")
	if err := os.WriteFile(name+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(name+".tmp", name)
}

// next çalıştırılacak sürümü seçer; boş sürüm "kendim" demektir.
func (d *Dir) next(self string) (version string, trial bool, err error) {
	s, err := d.read()
	if err != nil {
		return "", false, err
	}
	if s.Trial != "" {
		switch {
		case !Newer(s.Trial, self): // program elle daha yenisiyle değiştirilmiş
			err = d.change(func(s *state) { s.Trial, s.Attempts = "", 0 })
		case s.Attempts >= maxAttempts || !d.intact(s, s.Trial):
			err = d.demote(s.Trial)
		default:
			return s.Trial, true, d.change(func(s *state) { s.Attempts++ })
		}
		if err != nil {
			return "", false, err
		}
	}
	if Newer(s.Current, self) && d.intact(s, s.Current) {
		return s.Current, false, nil
	}
	return "", false, nil
}

// intact dosyanın indirildiği günkü gibi durduğunu söyler.
func (d *Dir) intact(s state, version string) bool {
	sum, err := hashOf(d.file(version, ServiceFile))
	return err == nil && sum == s.Hashes[version]
}

func (d *Dir) promote(version string) error {
	var keep []string
	err := d.change(func(s *state) {
		s.Previous, s.Current, s.Trial, s.Attempts, s.Failed = s.Current, version, "", 0, nil
		keep = []string{s.Current, s.Previous}
		for v := range s.Hashes {
			if !slices.Contains(keep, v) {
				delete(s.Hashes, v)
			}
		}
	})
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(d.path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if _, ok := parse(e.Name()); ok && !slices.Contains(keep, e.Name()) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(d.path, e.Name())))
		}
	}
	return err
}

func (d *Dir) demote(version string) error {
	return d.change(func(s *state) {
		s.Trial, s.Attempts, s.Failed = "", 0, &Failure{version, nowMilli()}
		if !slices.Contains(s.Bad, version) {
			s.Bad = append(s.Bad, version)
		}
	})
}

func hashOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}
