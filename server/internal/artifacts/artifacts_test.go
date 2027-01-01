package artifacts

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var ctx = context.Background()

type fake struct {
	engine.Engine
	asked     engine.ChatRequest
	reply     string
	truncated bool
	hold      chan struct{}
}

func (f *fake) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	f.asked = r
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		}
	}
	on(f.reply)
	return engine.Result{Truncated: f.truncated}, nil
}

func direct(_ context.Context, fn func() error) error { return fn() }

const doc = "Başlık 😀\n\nBirinci paragraf.\n\nİkinci paragraf.\n"

func setup(t *testing.T, f *fake) (*Editor, *store.Store, store.Artifact) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c, _ := s.CreateChat(ctx, store.LocalUserID, "m")
	a, err := s.AddArtifact(ctx, store.LocalUserID, c.ID, "x", "markdown", doc)
	if err != nil {
		t.Fatal(err)
	}
	return New(s, f, direct, func(string) int { return 8192 }), s, a
}

// span metnin karakter (rune) olarak yerini verir.
func span(part string) (int, int) {
	from := len([]rune(doc[:strings.Index(doc, part)]))
	return from, from + len([]rune(part))
}

func TestOnlyTheSelectionChanges(t *testing.T) {
	f := &fake{reply: "```\nYepyeni paragraf.\n```"}
	e, s, a := setup(t, f)
	from, to := span("Birinci paragraf.\n")
	if err := e.Start(ctx, store.LocalUserID, a.ID, Edit{Base: 1, From: from, To: to, Request: "değiştir", Model: "m"}); err != nil {
		t.Fatal(err)
	}
	e.wg.Wait()
	got, versions, _ := s.GetArtifact(ctx, store.LocalUserID, a.ID)
	if got.Content != "Başlık 😀\n\nYepyeni paragraf.\n\nİkinci paragraf.\n" || versions[0].Note != "değiştir" {
		t.Fatalf("%q %+v", got.Content, versions)
	}
	if st := e.State(a.ID); st.Running || st.ErrorCode != "" {
		t.Fatalf("%+v", st)
	}
}

func TestBrokenEditsLeaveTheDocument(t *testing.T) {
	for name, f := range map[string]*fake{"kesilen": {reply: "yarım", truncated: true}, "boş": {reply: "  "}} {
		e, s, a := setup(t, f)
		from, to := span("Birinci paragraf.")
		if err := e.Start(ctx, store.LocalUserID, a.ID, Edit{Base: 1, From: from, To: to, Request: "x", Model: "m"}); err != nil {
			t.Fatal(err)
		}
		e.wg.Wait()
		if got, _, _ := s.GetArtifact(ctx, store.LocalUserID, a.ID); got.Version != 1 || e.State(a.ID).ErrorCode == "" {
			t.Fatalf("%s: %+v %+v", name, got, e.State(a.ID))
		}
	}
}

func TestEditIsCheckedAndCancelled(t *testing.T) {
	f := &fake{reply: "x", hold: make(chan struct{})}
	e, s, a := setup(t, f)
	for _, bad := range []Edit{{Base: 1, From: 5, To: 2}, {Base: 1, From: 0, To: 10_000}, {Base: 1, From: 3, To: 3}} {
		bad.Request, bad.Model = "x", "m"
		if err := e.Start(ctx, store.LocalUserID, a.ID, bad); !errors.Is(err, ErrSelection) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	if err := e.Start(ctx, store.LocalUserID, a.ID, Edit{Base: 2, From: 0, To: 3, Request: "x", Model: "m"}); !errors.Is(err, store.ErrStale) {
		t.Fatal(err)
	}
	ok := Edit{Base: 1, From: 0, To: 3, Request: "x", Model: "m"}
	if err := e.Start(ctx, store.LocalUserID, a.ID, ok); err != nil {
		t.Fatal(err)
	}
	if err := e.Start(ctx, store.LocalUserID, a.ID, ok); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	e.Cancel(a.ID)
	e.wg.Wait()
	if got, _, _ := s.GetArtifact(ctx, store.LocalUserID, a.ID); got.Version != 1 || e.State(a.ID) != (State{}) {
		t.Fatalf("%+v %+v", got, e.State(a.ID))
	}
	long, _ := s.AddVersion(ctx, store.LocalUserID, a.ID, 1, strings.Repeat("uzun metin ", 5000), "")
	if err := e.Start(ctx, store.LocalUserID, a.ID, Edit{Base: long, From: 0, To: 50_000, Request: "x", Model: "m"}); !errors.Is(err, ErrTooLong) {
		t.Fatal(err)
	}
}
