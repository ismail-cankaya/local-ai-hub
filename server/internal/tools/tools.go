// Package tools modelin çağırabileceği araçları tanımlar (ADR-0028).
package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type Level string

const (
	Read    Level = "read"    // yalnızca okur
	Network Level = "network" // girdisi internete çıkar
	Write   Level = "write"
	Execute Level = "execute"
	Danger  Level = "danger" // silme, gönderme; kalıcı izin verilemez
)

// Call aracın hangi sohbet için, hangi girdiyle çağrıldığıdır.
type Call struct {
	UserID, ChatID string
	Args           json.RawMessage
}

// Result aracın modele döndürdüğüdür. Kaynaklar numaralanıp metnin önüne konur.
type Result struct {
	Text    string
	Sources []store.Source
	Files   []store.CallFile // kullanıcıya gösterilir, modele yalnızca adları metinde gider
}

type Tool struct {
	Name        string
	Level       Level
	Private     bool // kullanıcının dosyalarından içerik döndürür
	Description string
	Parameters  json.RawMessage // JSON Schema
	Run         func(ctx context.Context, c Call) (Result, error)
	Ready       func(ctx context.Context, c Call) bool   // nil: her zaman
	Describe    func(ctx context.Context, c Call) string // sohbete göre değişen açıklama
	Timeout     time.Duration                            // 0: genel sınır
	Alone       bool                                     // hazırsa bu türden olmayan araçlar kapanır
	Repeat      bool                                     // aynı girdiyle yeniden çağrılabilir
	Steps       int                                      // 0: genel adım sınırı
	Group       string                                   // birlikte açılıp kapanan araçların ortak adı
	OptIn       bool                                     // kullanıcı açana kadar kapalıdır
	Rules       string                                   // modele araçlarla birlikte verilen yönerge
}

// Info arayüzün gördüğü araçtır.
type Info struct {
	Name    string `json:"name"`
	Level   Level  `json:"level"`
	Enabled bool   `json:"enabled"`
}

var ErrUnknown = errors.New("böyle bir araç yok")

const (
	offKey = "tools_off"
	onKey  = "tools_on" // OptIn araçlardan açılanlar
)

func (t Tool) key() string { return cmp.Or(t.Group, t.Name) }

// Box araçları ve hangilerinin kapatıldığını tutar.
type Box struct {
	store *store.Store
	tools []Tool
	more  func(ctx context.Context, userID string) ([]Tool, error)
	mu    sync.Mutex // ayarı oku-değiştir-yaz
}

func NewBox(s *store.Store, list ...Tool) *Box { return &Box{store: s, tools: list} }

// Extend bağlantılardan gelen araçları da kutuya katar; onların açık olup olmadığını bağlantı bilir.
func (b *Box) Extend(more func(ctx context.Context, userID string) ([]Tool, error)) { b.more = more }

// Origin aracın hangi bağlantıdan geldiğidir; servisin kendi aracında boştur.
func Origin(name string) string {
	slug, _, ok := strings.Cut(name, "__")
	if !ok {
		return ""
	}
	return slug
}

func (b *Box) names(ctx context.Context, key string) (names []string, err error) {
	raw, err := b.store.Setting(ctx, key)
	if err != nil || raw == "" {
		return nil, err
	}
	return names, json.Unmarshal([]byte(raw), &names)
}

// enabled hangi araçların açık olduğunu söyleyen işlevi verir.
func (b *Box) enabled(ctx context.Context) (func(Tool) bool, error) {
	off, err := b.names(ctx, offKey)
	if err != nil {
		return nil, err
	}
	on, err := b.names(ctx, onKey)
	return func(t Tool) bool {
		if t.OptIn {
			return slices.Contains(on, t.key())
		}
		return !slices.Contains(off, t.key())
	}, err
}

// List araçları verir; bir gruptakiler tek satırdır.
func (b *Box) List(ctx context.Context) ([]Info, error) {
	enabled, err := b.enabled(ctx)
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, t := range b.tools {
		if !slices.ContainsFunc(out, func(i Info) bool { return i.Name == t.key() }) {
			out = append(out, Info{t.key(), t.Level, enabled(t)})
		}
	}
	return out, nil
}

func (b *Box) SetEnabled(ctx context.Context, name string, enabled bool) error {
	at := slices.IndexFunc(b.tools, func(t Tool) bool { return t.key() == name })
	if at < 0 {
		return ErrUnknown
	}
	key, listed := offKey, !enabled
	if b.tools[at].OptIn {
		key, listed = onKey, enabled
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	names, err := b.names(ctx, key)
	if err != nil {
		return err
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n == name })
	if listed {
		names = append(names, name)
	}
	raw, _ := json.Marshal(names)
	return b.store.SetSetting(ctx, key, string(raw))
}

// Available açık ve bu sohbette çalışabilecek araçları verir.
func (b *Box) Available(ctx context.Context, c Call) ([]Tool, error) {
	enabled, err := b.enabled(ctx)
	if err != nil {
		return nil, err
	}
	var out []Tool
	for _, t := range b.tools {
		if enabled(t) && (t.Ready == nil || t.Ready(ctx, c)) {
			if t.Describe != nil {
				t.Description = t.Describe(ctx, c)
			}
			out = append(out, t)
		}
	}
	if slices.ContainsFunc(out, func(t Tool) bool { return t.Alone }) {
		return slices.DeleteFunc(out, func(t Tool) bool { return !t.Alone }), nil
	}
	if b.more != nil {
		connected, err := b.more(ctx, c.UserID)
		return append(out, connected...), err
	}
	return out, nil
}

// Decode modelin verdiği girdiyi okur; hata modele geri gider ve düzeltmesini sağlar.
func Decode(args json.RawMessage, out any) error {
	if err := json.Unmarshal(args, out); err != nil {
		return fmt.Errorf("girdi okunamadı: %w", err)
	}
	return nil
}
