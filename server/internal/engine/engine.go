// Package engine model motorlarının ortak arayüzünü tanımlar (ADR-0003).
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrUnavailable   = errors.New("motor çalışmıyor")
	ErrOutdated      = errors.New("motor sürümü eski")
	ErrModelNotFound = errors.New("model bulunamadı")
)

type Model struct {
	Name         string `json:"name"`
	SizeBytes    int64  `json:"sizeBytes"`
	Parameters   string `json:"parameters"`
	Quantization string `json:"quantization"`
	Vision       bool   `json:"vision"`    // görsel okuyabilir
	Tools        bool   `json:"tools"`     // araç çağırabilir
	Embedding    bool   `json:"embedding"` // yalnızca arama vektörü üretir, sohbet edemez
}

type Message struct {
	Role    string
	Content string
	Images  [][]byte
	Calls   []ToolCall // modelin istediği araçlar
	Tool    string     // Role tool ise sonucu verilen araç
}

// ToolCall modelin istediği araç çağrısıdır; Arguments her zaman bir JSON nesnesidir.
type ToolCall struct {
	Name      string
	Arguments json.RawMessage
}

// ToolSpec modele anlatılan araçtır; Parameters JSON Schema'dır.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type ChatRequest struct {
	Model         string
	Messages      []Message
	ContextTokens int
	MaxTokens     int
	Temperature   *float64 // nil: modelin varsayılanı
	TopP          *float64
	Seed          *int
	Stop          []string
	Tools         []ToolSpec
	Format        json.RawMessage // doluysa cevap bu JSON şemasına uyar; `"json"` herhangi bir JSON'dur
}

type Result struct {
	PromptTokens int
	OutputTokens int
	Generation   time.Duration // yalnızca üretim; model yükleme ve soru okuma hariç
	Truncated    bool          // cevap uzunluk sınırında kesildi
	Calls        []ToolCall
}

type Engine interface {
	Name() string
	Version(ctx context.Context) (string, error)
	Models(ctx context.Context) ([]Model, error)
	// Chat her metin parçası için onText'i çağırır; üretim bitince döner.
	Chat(ctx context.Context, req ChatRequest, onText func(string)) (Result, error)
}

// Embedder metinlerin arama vektörünü çıkarabilen motorların ek arayüzüdür.
type Embedder interface {
	Embed(ctx context.Context, model string, texts []string) ([][]float32, error)
}

// PullProgress tek bir model katmanının indirme durumudur.
type PullProgress struct {
	Digest    string
	Total     int64
	Completed int64
}

// ModelStore modelleri indirebilen ve silebilen motorların ek arayüzüdür.
type ModelStore interface {
	Pull(ctx context.Context, name string, onProgress func(PullProgress)) error
	Delete(ctx context.Context, name string) error
	Loaded(ctx context.Context) ([]LoadedModel, error)
	Load(ctx context.Context, name string, contextTokens int) error
	Context(ctx context.Context, name string) (ContextInfo, error)
	Unload(ctx context.Context, name string) error
}

// ContextInfo modelin bağlam sınırıdır. TokenBytes her jetonun bellekte tuttuğu yerin tahminidir; bilinmiyorsa sıfır.
type ContextInfo struct {
	Max        int
	TokenBytes int64
}

// UnloadAll bellekteki bütün modelleri boşaltır; Open WebUI'nin yüklediği de buna dahildir.
func UnloadAll(ctx context.Context, m ModelStore) error {
	loaded, err := m.Loaded(ctx)
	for _, l := range loaded {
		if err == nil {
			err = m.Unload(ctx, l.Name)
		}
	}
	return err
}

// LoadedModel bellekte duran modeldir; OnGPU kartta duran bayt sayısıdır.
type LoadedModel struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	OnGPU int64  `json:"onGpu"`
}
