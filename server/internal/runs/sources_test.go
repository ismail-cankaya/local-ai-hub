package runs

import (
	"context"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type fakeSearch struct {
	hits []store.PartHit
	last string
}

func (f *fakeSearch) Search(_ context.Context, _ string, _ []string, q string) ([]store.PartHit, error) {
	f.last = q
	return f.hits, nil
}

func knowledgeChat(t *testing.T, find *fakeSearch) (*Manager, *store.Store, *replyEngine, string) {
	t.Helper()
	m, s, _, _ := setup(t)
	e := &replyEngine{reply: func(engine.ChatRequest) string { return "Salı günü [1]" }}
	m.engine, m.opts.Search = e, find
	c, err := s.AddCollection(ctx, store.LocalUserID, "Notlar", "")
	if err != nil {
		t.Fatal(err)
	}
	chat, err := s.CreateChatWith(ctx, store.LocalUserID, store.NewChat{Model: "m", CollectionID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	return m, s, e, chat.ID
}

func TestAnswerKeepsItsNumberedSources(t *testing.T) {
	find := &fakeSearch{hits: []store.PartHit{{FileID: "f", Name: "a.md", Label: "satır 1-3", Text: "Toplantı salı"}, {FileID: "g", Name: "b.md", Label: "sayfa 2", Text: "Bütçe"}}}
	m, s, e, chat := knowledgeChat(t, find)
	waitStatus(t, s, send(t, m, chat, "toplantı ne zaman").RunID, store.StatusComplete)
	if got := lastText(e.asked[0]); !strings.Contains(got, "[1] a.md, satır 1-3\nToplantı salı") || !strings.Contains(got, "[2] b.md") {
		t.Fatalf("%s", got)
	}
	path, _ := s.ActivePath(ctx, store.LocalUserID, chat)
	if src := path[1].Sources; len(src) != 2 || src[0].N != 1 || src[0].Name != "a.md" || src[0].Text != "Toplantı salı" {
		t.Fatalf("%+v", src)
	}
	// Kısa devam sorusu önceki soruyla birlikte aranır.
	waitStatus(t, s, send(t, m, chat, "peki nerede").RunID, store.StatusComplete)
	if !strings.Contains(find.last, "toplantı") {
		t.Fatalf("%q", find.last)
	}
}

func TestNothingFoundIsSaidWithoutTheModel(t *testing.T) {
	m, s, e, chat := knowledgeChat(t, &fakeSearch{})
	run := waitStatus(t, s, send(t, m, chat, "jüpiter").RunID, store.StatusComplete)
	if len(e.asked) != 0 || !strings.Contains(run.Content, "bulamadım") {
		t.Fatalf("%d %q", len(e.asked), run.Content)
	}
}

func TestProjectChatAnswersEvenWithoutSources(t *testing.T) {
	m, s, e, _ := knowledgeChat(t, &fakeSearch{})
	p, err := s.SaveProject(ctx, store.LocalUserID, store.Project{Name: "A"}, "")
	if err != nil {
		t.Fatal(err)
	}
	chat, _ := s.CreateChatWith(ctx, store.LocalUserID, store.NewChat{Model: "m", ProjectID: p.ID})
	waitStatus(t, s, send(t, m, chat.ID, "merhaba").RunID, store.StatusComplete)
	if len(e.asked) != 1 {
		t.Fatalf("%d istek", len(e.asked))
	}
}
