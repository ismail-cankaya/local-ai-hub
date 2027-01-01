package workspace

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
)

// News asıl klasörde, kopya alındıktan sonra olanlardır.
type News struct {
	Behind  int      `json:"behind"`            // kopyaya alınabilecek dosya
	Clashes []string `json:"clashes,omitempty"` // iki tarafta da değişmiş dosyalar
}

func same(a, b []byte) bool { return (a == nil) == (b == nil) && bytes.Equal(a, b) }

// news asıl klasörü kopyayla karşılaştırır ve alınabilecek her dosyayı take'e verir.
// Modelin dokunduğu dosya ancak iki taraf aynı içeriğe vardıysa alınır.
func news(real, base, work *os.Root, take func(name string, now []byte) error) (out News, err error) {
	current, _, err := list(real)
	if err != nil {
		return out, err
	}
	known, _, err := list(base)
	if err != nil {
		return out, err
	}
	names := map[string]bool{} // asıl klasörde duruyor mu
	for _, n := range known {
		names[n] = false
	}
	for _, n := range current {
		names[n] = true
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		var now []byte
		if names[name] {
			if now, err = read(real, name); err != nil {
				return out, err
			}
		} else if _, err := real.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			continue // duruyor ama artık kopyalanmıyor: çok büyümüş ya da bağlantı olmuş
		}
		before, err := read(base, name)
		if err != nil {
			return out, err
		}
		if same(now, before) {
			continue
		}
		mine, err := read(work, name)
		if err != nil {
			return out, err
		}
		if !same(mine, before) && !same(mine, now) {
			out.Clashes = append(out.Clashes, name)
			continue
		}
		out.Behind++
		if take != nil {
			if err := take(name, now); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// Refresh asıl klasördeki yenilikleri kopyaya alır; modelin değiştirdiği dosyaya dokunmaz. Dönen Behind alınan dosya sayısıdır.
func (s *Service) Refresh(ctx context.Context, userID, id string) (News, error) {
	w, err := s.store.Workspace(ctx, userID, id)
	if err != nil {
		return News{}, err
	}
	defer s.lock(id)()
	base, work, done, err := s.both(id)
	if err != nil {
		return News{}, err
	}
	defer done()
	real, err := os.OpenRoot(w.Folder)
	if err != nil {
		return News{}, knowledge.ErrFolderMissing
	}
	defer real.Close()
	return news(real, base, work, func(name string, now []byte) error {
		// Önce kopya: yarıda kalırsa sonraki yenileme aynı dosyayı tamamlar.
		if err := set(work, name, now); err != nil {
			return err
		}
		return set(base, name, now)
	})
}
