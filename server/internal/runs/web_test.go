package runs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
)

type fakeWeb struct {
	pages   []websearch.Page
	err     error
	off     bool
	queries []string
	opened  []string
}

func (f *fakeWeb) Ready(context.Context) bool { return !f.off }
func (f *fakeWeb) Lookup(_ context.Context, q string) ([]websearch.Page, error) {
	f.queries = append(f.queries, q)
	return f.pages, f.err
}

func (f *fakeWeb) Open(_ context.Context, links []string) []websearch.Page {
	f.opened = append(f.opened, links...)
	return f.pages
}

func TestLinksAreOpenedWithoutSearching(t *testing.T) {
	web := &fakeWeb{pages: twoPages[:1], off: true} // bağlantı açmak için arama sağlayıcısı gerekmez
	m, s, e, chat := webSetup(t, web)
	link := "https://www.banka.example/kur"
	turn := sendWeb(t, m, chat, "Özetle: ("+link+"), "+link+" ve http://b.example/x.")
	waitStatus(t, s, turn.RunID, store.StatusComplete)
	if len(web.queries) != 0 || strings.Join(web.opened, " ") != link+" http://b.example/x" {
		t.Fatalf("aranan %v, açılan %v", web.queries, web.opened)
	}
	path, _ := s.ActivePath(ctx, store.LocalUserID, chat)
	if path[1].SearchQuery != link+" http://b.example/x" || len(path[1].Sources) != 1 || !strings.Contains(lastText(e.asked[0]), "Dolar 41 lira") {
		t.Fatalf("%+v", path[1])
	}
	waitStatus(t, s, send(t, m, chat, "işaretsiz "+link).RunID, store.StatusComplete)
	if len(web.opened) != 2 {
		t.Fatal("işaret yokken bağlantı açılmamalı")
	}
}

func webSetup(t *testing.T, web *fakeWeb) (*Manager, *store.Store, *replyEngine, string) {
	t.Helper()
	m, s, e, chat := memorySetup(t, func(r engine.ChatRequest) string {
		if r.Messages[0].Content == queryPrompt {
			return "\"dolar kuru dün\"\nbaşka satır"
		}
		return "Cevap [1][2]"
	})
	m.opts.Web = web
	return m, s, e, chat
}

func sendWeb(t *testing.T, m *Manager, chat, text string) store.Turn {
	t.Helper()
	turn, err := m.SendWith(ctx, store.LocalUserID, chat, text, "m", store.Attachments{Web: true})
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

var twoPages = []websearch.Page{{Title: "Banka", URL: "https://www.banka.example/kur", Text: "Dolar 41 lira"}, {Title: "Haber", URL: "https://haber.example/a", Text: strings.Repeat("uzun metin satırı\n", 5000)}}

func TestNoSearchWithoutTheMark(t *testing.T) {
	web := &fakeWeb{pages: twoPages}
	m, s, _, chat := webSetup(t, web)
	waitStatus(t, s, send(t, m, chat, "dolar kaç lira").RunID, store.StatusComplete)
	if len(web.queries) != 0 {
		t.Fatalf("izinsiz arama: %v", web.queries)
	}
	web.off = true
	if _, err := m.SendWith(ctx, store.LocalUserID, chat, "x", "m", store.Attachments{Web: true}); !errors.Is(err, websearch.ErrOff) {
		t.Fatalf("%v", err)
	}
}

func TestWebAnswerKeepsPagesAndQuery(t *testing.T) {
	web := &fakeWeb{pages: twoPages}
	m, s, e, chat := webSetup(t, web)
	_, _ = s.AddMemory(ctx, store.LocalUserID, "gizli hatıra", false)
	turn := sendWeb(t, m, chat, "dolar kaç lira")
	waitStatus(t, s, turn.RunID, store.StatusComplete)
	if len(web.queries) != 1 || web.queries[0] != "dolar kaç lira" {
		t.Fatalf("%v", web.queries)
	}
	if got := lastText(e.asked[0]); !strings.Contains(got, "[1] Banka") || !strings.Contains(got, "Dolar 41 lira") || !strings.Contains(got, "[2] Haber") || EstimateTokens(got) > m.opts.ContextTokens-replyReserve {
		t.Fatalf("%d parça: %.300s", EstimateTokens(got), got)
	}
	path, _ := s.ActivePath(ctx, store.LocalUserID, chat)
	if !path[0].Web || path[1].SearchQuery != "dolar kaç lira" || len(path[1].Sources) != 2 || path[1].Sources[0].URL != "https://www.banka.example/kur" || path[1].Sources[0].Label != "banka.example" {
		t.Fatalf("%+v", path)
	}

	// Devam sorusunda sorguyu model yazar; hafıza bu isteğe girmez.
	waitStatus(t, s, sendWeb(t, m, chat, "peki dün?").RunID, store.StatusComplete)
	if web.queries[1] != "dolar kuru dün" {
		t.Fatalf("%v", web.queries)
	}
	for _, r := range e.asked {
		if r.Messages[0].Content == queryPrompt && strings.Contains(lastText(r), "gizli") {
			t.Fatal("hafıza arama sorgusunu yazan isteğe girdi")
		}
	}

	// Yeniden üretince de aranır, işaret sorudadır.
	path, _ = s.ActivePath(ctx, store.LocalUserID, chat)
	again, err := m.Regenerate(ctx, store.LocalUserID, chat, path[3].ID, "m")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, s, again.RunID, store.StatusComplete)
	if len(web.queries) != 3 {
		t.Fatalf("%v", web.queries)
	}
}

func TestSearchFailureIsNotHidden(t *testing.T) {
	web := &fakeWeb{err: websearch.ErrKey}
	m, s, e, chat := webSetup(t, web)
	if run := waitStatus(t, s, sendWeb(t, m, chat, "haber").RunID, store.StatusFailed); run.ErrorCode != "web_search_key" {
		t.Fatalf("%q", run.ErrorCode)
	}
	web.err = nil
	run := waitStatus(t, s, sendWeb(t, m, chat, "haber ne").RunID, store.StatusComplete)
	for _, r := range e.asked {
		if r.Messages[0].Content != queryPrompt {
			t.Fatal("okunan sayfa yokken model cevap yazdı")
		}
	}
	if run.Content != noPages {
		t.Fatalf("%q", run.Content)
	}
}
