// Package websearch web'de arar ve bulunan sayfaları okur (ADR-0019).
package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/secret"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var (
	ErrOff     = errors.New("arama sağlayıcısı seçilmedi")
	ErrKey     = errors.New("arama anahtarı kabul edilmedi")
	ErrFailed  = errors.New("arama yapılamadı")
	ErrAddress = errors.New("arama adresi geçersiz")
)

const (
	settingsKey = "web_search"
	maxResults  = 5
	maxPages    = 3
	timeout     = 15 * time.Second
)

type Result struct{ Title, URL, Snippet string }

type Page struct{ Title, URL, Text string }

// Settings arayüzle konuşulan ayardır. Key yalnızca yazılır, okunurken HasKey döner.
type Settings struct {
	Provider string `json:"provider"` // boş: kapalı
	URL      string `json:"url,omitempty"`
	Key      string `json:"key,omitempty"`
	HasKey   bool   `json:"hasKey"`
}

type saved struct{ Provider, URL, Key string }

type provider interface {
	search(ctx context.Context, query string) ([]Result, error)
}

type Searcher struct {
	store    *store.Store
	provider func(context.Context) (provider, error)
	open     func(context.Context, string) (Page, error)
}

func New(s *store.Store) *Searcher {
	x := &Searcher{store: s}
	x.provider, x.open = x.configured, x.read
	return x
}

func (x *Searcher) load(ctx context.Context) (v saved, err error) {
	raw, err := x.store.Setting(ctx, settingsKey)
	if err != nil || raw == "" {
		return v, err
	}
	return v, json.Unmarshal([]byte(raw), &v)
}

func (x *Searcher) Settings(ctx context.Context) (Settings, error) {
	v, err := x.load(ctx)
	return Settings{Provider: v.Provider, URL: v.URL, HasKey: v.Key != ""}, err
}

// Configure ayarı kaydeder; Key boşsa eldeki anahtar kalır.
func (x *Searcher) Configure(ctx context.Context, in Settings) error {
	old, err := x.load(ctx)
	if err != nil {
		return err
	}
	next := saved{Provider: in.Provider, URL: strings.TrimRight(strings.TrimSpace(in.URL), "/"), Key: old.Key}
	switch in.Provider {
	case "", "tavily":
		next.URL = ""
	case "searxng":
		if u, err := url.Parse(next.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return ErrAddress
		}
	default:
		return ErrAddress
	}
	if key := strings.TrimSpace(in.Key); key != "" {
		if next.Key, err = secret.Protect(key); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return x.store.SetSetting(ctx, settingsKey, string(raw))
}

func (x *Searcher) Ready(ctx context.Context) bool {
	_, err := x.configured(ctx)
	return err == nil
}

func (x *Searcher) configured(ctx context.Context) (provider, error) {
	v, err := x.load(ctx)
	if err != nil {
		return nil, err
	}
	switch v.Provider {
	case "searxng":
		return searxng{base: v.URL}, nil
	case "tavily":
		if v.Key == "" {
			return nil, ErrOff
		}
		key, err := secret.Reveal(v.Key)
		if err != nil {
			return nil, ErrKey // başka bilgisayardan gelen yedek
		}
		return tavily{base: "https://api.tavily.com", key: key}, nil
	}
	return nil, ErrOff
}

// Lookup arar ve ilk sonuçlardan okunabilen en çok üç sayfayı sırasıyla döner.
func (x *Searcher) Lookup(ctx context.Context, query string) ([]Page, error) {
	p, err := x.provider(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*timeout)
	defer cancel()
	results, err := p.search(ctx, query)
	if err != nil {
		return nil, err
	}
	return x.openAll(ctx, results[:min(len(results), maxResults)]), nil
}

// Open verilen sayfaları açar; okunamayanlar atlanır.
func (x *Searcher) Open(ctx context.Context, links []string) []Page {
	ctx, cancel := context.WithTimeout(ctx, 2*timeout)
	defer cancel()
	results := make([]Result, len(links))
	for i, l := range links {
		results[i].URL = l
	}
	return x.openAll(ctx, results)
}

func (x *Searcher) openAll(ctx context.Context, results []Result) (out []Page) {
	pages := make([]Page, len(results))
	var wg sync.WaitGroup
	for i, r := range results {
		wg.Go(func() {
			page, err := x.open(ctx, r.URL)
			if err != nil || page.Text == "" {
				return
			}
			if page.Title == "" {
				page.Title = r.Title
			}
			pages[i] = page
		})
	}
	wg.Wait()
	for _, page := range pages {
		if page.Text != "" && len(out) < maxPages {
			out = append(out, page)
		}
	}
	return out
}

var client = &http.Client{Timeout: timeout}

type tavily struct{ base, key string }

func (t tavily) search(ctx context.Context, query string) ([]Result, error) {
	body, err := json.Marshal(map[string]any{"query": query, "max_results": maxResults, "search_depth": "basic", "include_answer": false, "include_raw_content": false})
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base+"/search", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+t.key)
	return results(r)
}

type searxng struct{ base string }

func (s searxng) search(ctx context.Context, query string) ([]Result, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/search?"+url.Values{"q": {query}, "format": {"json"}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	return results(r)
}

// results iki sağlayıcının da ortak olan cevap biçimini okur.
func results(r *http.Request) ([]Result, error) {
	resp, err := client.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, ErrKey
	default:
		return nil, fmt.Errorf("%w: sağlayıcı %d döndü", ErrFailed, resp.StatusCode)
	}
	var out struct {
		Results []struct{ Title, URL, Content string }
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	list := []Result{}
	for _, x := range out.Results {
		if strings.HasPrefix(x.URL, "https://") || strings.HasPrefix(x.URL, "http://") {
			list = append(list, Result{Title: x.Title, URL: x.URL, Snippet: x.Content})
		}
	}
	return list, nil
}
