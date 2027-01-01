// Package apps başka uygulamalara OpenAI uyumlu API ve MCP sunucusu açar (ADR-0036).
package apps

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	maxBody    = 32 << 20 // görseller base64 gelir
	maxAtOnce  = 4        // bir uygulamanın aynı anda süren ve bekleyen isteği
	tokenStart = "hub-"
)

// Queue sohbetlerle ortak ekran kartı sırasıdır.
type Queue interface {
	Exclusive(ctx context.Context, fn func() error) error
	ContextTokens(model string) int
}

type Searcher interface {
	Search(ctx context.Context, userID string, collections []string, question string) ([]store.PartHit, error)
}

type Service struct {
	store  *store.Store
	engine engine.Engine
	queue  Queue
	search Searcher
	mux    *http.ServeMux
	beat   time.Duration

	mu   sync.Mutex
	busy map[string]int
}

func New(st *store.Store, e engine.Engine, q Queue, search Searcher) *Service {
	s := &Service{store: st, engine: e, queue: q, search: search, mux: http.NewServeMux(), beat: 10 * time.Second, busy: map[string]int{}}
	s.mux.HandleFunc("GET /v1/models", s.models)
	s.mux.HandleFunc("GET /v1/models/{model...}", s.model)
	s.mux.HandleFunc("POST /v1/chat/completions", s.chat)
	s.mux.HandleFunc("POST /v1/embeddings", s.embeddings)
	s.mux.Handle("/mcp", s.mcp())
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, &failure{http.StatusNotFound, "not_found", "Bu uç yok: " + r.Method + " " + r.URL.Path})
	})
	return s
}

// Mine isteğin bu servise ait olup olmadığını söyler.
func Mine(path string) bool { return strings.HasPrefix(path, "/v1/") || path == "/mcp" }

// NewToken anahtarı ve saklanacak özetini verir.
func NewToken() (token, hash string) {
	token = tokenStart + rand.Text() + rand.Text()
	return token, access.Hash(token)
}

type appKey struct{}

func appOf(ctx context.Context) store.App {
	a, _ := ctx.Value(appKey{}).(store.App)
	return a
}

// ServeHTTP her isteği anahtarla tanır; başka hiçbir kimlik geçmez.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	kind, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(kind, "Bearer") || !strings.HasPrefix(token, tokenStart) {
		writeError(w, &failure{http.StatusUnauthorized, "invalid_api_key", "Uygulama anahtarı gerekli: Authorization: Bearer hub-…"})
		return
	}
	a, err := s.store.AppByToken(r.Context(), access.Hash(token))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, &failure{http.StatusUnauthorized, "invalid_api_key", "Anahtar geçersiz ya da iptal edilmiş."})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	s.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), appKey{}, a)))
}

// begin sınırları denetler ve isteği kaydeden fonksiyonu döner.
func (s *Service) begin(ctx context.Context, kind, model string) (end func(res engine.Result, err error), err error) {
	a, started := appOf(ctx), time.Now()
	record := func(res engine.Result, err error) {
		c := store.AppCall{Kind: kind, Model: model, PromptTokens: res.PromptTokens, OutputTokens: res.OutputTokens, DurationMS: time.Since(started).Milliseconds()}
		if err != nil {
			c.ErrorCode = asFailure(err).code
		}
		if err := s.store.AddAppCall(context.WithoutCancel(ctx), a.ID, c); err != nil {
			slog.Error("uygulama isteği kaydedilemedi", "hata", err)
		}
	}
	s.mu.Lock()
	today, err := s.store.AppToday(ctx, a.ID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	full := s.busy[a.ID] >= maxAtOnce
	over := a.DailyLimit > 0 && today+s.busy[a.ID] >= a.DailyLimit
	if !full && !over {
		s.busy[a.ID]++
	}
	s.mu.Unlock()
	// Reddedilen istek sayılmaz; yoksa yineleyen bir uygulama kendi kaydını şişirirdi.
	if over {
		return nil, &failure{http.StatusTooManyRequests, "daily_limit", "Bu anahtarın günlük sınırı doldu."}
	}
	if full {
		return nil, &failure{http.StatusTooManyRequests, "too_many_requests", "Bu anahtarla aynı anda en çok 4 istek sürebilir."}
	}
	return func(res engine.Result, err error) {
		record(res, err) // önce kayıt: sayım boşluk bırakmasın
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.busy[a.ID]--; s.busy[a.ID] == 0 {
			delete(s.busy, a.ID)
		}
	}, nil
}

// failure istemciye OpenAI biçiminde dönen hatadır.
type failure struct {
	status  int
	code    string
	message string
}

func (f *failure) Error() string { return f.message }

func bad(message string) error { return &failure{http.StatusBadRequest, "invalid_request", message} }

func asFailure(err error) *failure {
	var f *failure
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &f):
		return f
	case errors.As(err, &tooBig):
		return &failure{http.StatusRequestEntityTooLarge, "request_too_large", "İstek 32 MB'tan büyük."}
	case errors.Is(err, context.Canceled):
		return &failure{499, "cancelled", "İstek kesildi."}
	case errors.Is(err, engine.ErrModelNotFound):
		return &failure{http.StatusNotFound, "model_not_found", "Model kurulu değil."}
	case errors.Is(err, engine.ErrUnavailable):
		return &failure{http.StatusServiceUnavailable, "engine_unavailable", "Model motoru çalışmıyor."}
	}
	slog.Error("uygulama isteği başarısız", "hata", err)
	return &failure{http.StatusInternalServerError, runs.ErrorCode(err), "İstek tamamlanamadı."}
}

func errorBody(err error) (int, map[string]any) {
	f := asFailure(err)
	kind := "invalid_request_error"
	switch {
	case f.status == http.StatusUnauthorized:
		kind = "authentication_error"
	case f.status == http.StatusTooManyRequests:
		kind = "rate_limit_error"
	case f.status >= 500:
		kind = "server_error"
	}
	return f.status, map[string]any{"error": map[string]any{"message": f.message, "type": kind, "code": f.code, "param": nil}}
}

func writeError(w http.ResponseWriter, err error) {
	status, body := errorBody(err)
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readBody(r *http.Request, out any) error {
	err := json.NewDecoder(r.Body).Decode(out)
	var tooBig *http.MaxBytesError
	var f *failure
	if err == nil || errors.As(err, &tooBig) || errors.As(err, &f) {
		return err
	}
	return bad("İstek gövdesi okunamadı: " + err.Error())
}

// find anahtara açık, kurulu modeli bulur.
func (s *Service) find(ctx context.Context, name string) (engine.Model, error) {
	missing := &failure{http.StatusNotFound, "model_not_found", "Bu anahtara açık böyle bir model yok: " + name}
	if name == "" {
		return engine.Model{}, bad("model alanı gerekli.")
	}
	models, err := s.engine.Models(ctx)
	if err != nil {
		return engine.Model{}, err
	}
	for _, m := range models {
		if (m.Name == name || m.Name == name+":latest") && appOf(ctx).MayUse(m.Name) {
			return m, nil
		}
	}
	return engine.Model{}, missing
}

type modelInfo struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

func (s *Service) models(w http.ResponseWriter, r *http.Request) {
	models, err := s.engine.Models(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	list := []modelInfo{}
	for _, m := range models {
		if appOf(r.Context()).MayUse(m.Name) {
			list = append(list, modelInfo{m.Name, "model", 0, "local"})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": list})
}

func (s *Service) model(w http.ResponseWriter, r *http.Request) {
	m, err := s.find(r.Context(), r.PathValue("model"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, modelInfo{m.Name, "model", 0, "local"})
}
