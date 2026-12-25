package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
)

type library struct {
	off   bool
	asked []string
}

func (l *library) Ready(context.Context) bool { return !l.off }
func (l *library) Open(context.Context, []string) []websearch.Page {
	panic("alt sorudaki bağlantı açılmamalı")
}

func (l *library) Lookup(_ context.Context, q string) ([]websearch.Page, error) {
	l.asked = append(l.asked, q)
	n := string(rune('0' + len(l.asked)))
	return []websearch.Page{{Title: "Sayfa " + n, URL: "https://site" + n + ".org/a(b)", Text: "Bilgi " + n}}, nil
}

type scholar struct{ *brain }

func (s scholar) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	last := r.Messages[len(r.Messages)-1].Content
	switch {
	case strings.Contains(string(r.Format), "conflicts"):
		on(`{"conflicts":[{"first":"Ucuz [1]","second":"Pahalı [2]"},{"first":"Aynı [1]","second":"kaynak [1]"},{"first":"Kaynaksız","second":"iddia [2]"}]}`)
	case strings.Contains(string(r.Format), "unsupported"):
		on(`{"unsupported":[2]}`)
	case r.Format != nil:
		on(`{"steps":["kahve fiyatı https://yerel.example","kahve eleştirisi"]}`)
	case strings.Contains(last, "Bulgulardan raporu yaz"):
		on("Giriş cümlesi kaynaksız.\n\n## Fiyat\nUcuzdur [1]. Dr. Kaya uydurma dedi [1]. Olmayan kaynak [9].\n- Pahalıdır [2].\n\n## Boş\nHiç kaynak yok.")
	default:
		on("Bulgu [1].")
	}
	return engine.Result{}, nil
}

func TestResearchKeepsOnlyBackedSentences(t *testing.T) {
	w := start(t)
	web := &library{off: true}
	w.close()
	st, err := store.Open(w.path)
	if err != nil {
		t.Fatal(err)
	}
	w.st = st
	mind := scholar{w.b}
	w.r = runs.New(w.st, mind, runs.Options{ContextTokens: 8192, FlushEvery: time.Millisecond, Web: web})
	w.m = NewManager(w.st, w.r, mind, Options{Web: web})
	in := New{Kind: Research, Goal: "Kahve pahalı mı?", Model: "m", Minutes: 5, Calls: 5}
	if _, err := w.m.Create(ctx, store.LocalUserID, in); !errors.Is(err, websearch.ErrOff) {
		t.Fatal(err)
	}
	web.off = false
	j, err := w.m.Create(ctx, store.LocalUserID, in)
	if err != nil {
		t.Fatal(err)
	}
	if w.until(j.ID, store.JobWaitingPlan); len(web.asked) != 0 {
		t.Fatal("onaydan önce sorgu çıktı")
	}
	w.decide(j.ID, Approve)
	j = w.until(j.ID, store.JobComplete)
	if len(web.asked) != 2 || web.asked[1] != "kahve eleştirisi" {
		t.Fatal(web.asked)
	}
	a, _, err := w.st.GetArtifact(ctx, store.LocalUserID, j.ArtifactID)
	if err != nil || a.ChatID != j.ChatID || a.Language != "markdown" {
		t.Fatalf("%+v %v", a, err)
	}
	const want = `# Kahve pahalı mı?

## Fiyat

Ucuzdur [\[1\]](https://site1.org/a%28b%29).
- Pahalıdır [\[2\]](https://site2.org/a%28b%29).

## Çelişen bilgiler

- Ucuz [\[1\]](https://site1.org/a%28b%29)
  - Buna karşılık: Pahalı [\[2\]](https://site2.org/a%28b%29)

## Kaynaklar

1. [Sayfa 1](https://site1.org/a%28b%29), site1.org
2. [Sayfa 2](https://site2.org/a%28b%29), site2.org

## Doğrulanamayanlar

Model bunları da yazdı, ama kaynağı yok ya da kaynağında bulunamadı:

- Giriş cümlesi kaynaksız.
- Dr. Kaya uydurma dedi.
- Olmayan kaynak.
- Hiç kaynak yok.
`
	if a.Content != want {
		t.Fatal(a.Content)
	}
}

func TestUncheckedReportSaysSo(t *testing.T) {
	got := compose("Soru", "Tek [1].", []store.Source{{N: 1, Name: "A]*b", Label: "x", URL: "https://x"}}, nil, nil, false, false)
	for _, part := range []string{"karşılaştırılamadı", "Çelişkiler denetlenemedi", "[A)b](https://x)"} {
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
	if got := compose("Soru", "Kaynaksız.", nil, nil, nil, true, true); !strings.Contains(got, "bulgu çıkmadı") {
		t.Fatal(got)
	}
}
