// Package tools modelin çağırabileceği araçları tanımlar (ADR-0028).
package tools

import (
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
	Rules       string                                   // modele araçlarla birlikte verilen yönerge
}

// Info arayüzün gördüğü araçtır.
type Info struct {
	Name    string `json:"name"`
	Level   Level  `json:"level"`
	Enabled bool   `json:"enabled"`
}

var ErrUnknown = errors.New("böyle bir araç yok")

const offKey = "tools_off"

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

func (b *Box) off(ctx context.Context) (names []string, err error) {
	raw, err := b.store.Setting(ctx, offKey)
	if err != nil || raw == "" {
		return nil, err
	}
	return names, json.Unmarshal([]byte(raw), &names)
}

func (b *Box) List(ctx context.Context) ([]Info, error) {
	off, err := b.off(ctx)
	out := []Info{}
	for _, t := range b.tools {
		out = append(out, Info{t.Name, t.Level, !slices.Contains(off, t.Name)})
	}
	return out, err
}

func (b *Box) SetEnabled(ctx context.Context, name string, enabled bool) error {
	if !slices.ContainsFunc(b.tools, func(t Tool) bool { return t.Name == name }) {
		return ErrUnknown
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	off, err := b.off(ctx)
	if err != nil {
		return err
	}
	off = slices.DeleteFunc(off, func(n string) bool { return n == name })
	if !enabled {
		off = append(off, name)
	}
	raw, _ := json.Marshal(off)
	return b.store.SetSetting(ctx, offKey, string(raw))
}

// Available açık ve bu sohbette çalışabilecek araçları verir.
func (b *Box) Available(ctx context.Context, c Call) ([]Tool, error) {
	off, err := b.off(ctx)
	if err != nil {
		return nil, err
	}
	var out []Tool
	for _, t := range b.tools {
		if !slices.Contains(off, t.Name) && (t.Ready == nil || t.Ready(ctx, c)) {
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
