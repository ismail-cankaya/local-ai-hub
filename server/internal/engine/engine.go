// Package engine model motorlarının ortak arayüzünü tanımlar (ADR-0003).
package engine

import (
	"context"
	"errors"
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
}

type Message struct {
	Role    string
	Content string
}

type ChatRequest struct {
	Model         string
	Messages      []Message
	ContextTokens int
	MaxTokens     int
}

type Result struct {
	PromptTokens int
	OutputTokens int
	Truncated    bool // cevap uzunluk sınırında kesildi
}

type Engine interface {
	Name() string
	Version(ctx context.Context) (string, error)
	Models(ctx context.Context) ([]Model, error)
	// Chat her metin parçası için onText'i çağırır; üretim bitince döner.
	Chat(ctx context.Context, req ChatRequest, onText func(string)) (Result, error)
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
}
