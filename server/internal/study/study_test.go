package study

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type fake struct {
	engine.Engine
	asked  []engine.ChatRequest
	answer func(n int, prompt string) (string, error)
}

func (f *fake) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	f.asked = append(f.asked, r)
	text, err := f.answer(len(f.asked), r.Messages[1].Content)
	on(text)
	return engine.Result{}, errors.Join(err, ctx.Err())
}

func direct(_ context.Context, fn func() error) error { return fn() }

const note = "Fotosentez, bitkilerin ışık enerjisini kimyasal enerjiye çevir-\nmesidir. İlk kez 1779'da Jan Ingenhousz ışığın gerekli olduğunu gösterdi."

func setup(t *testing.T, f *fake, parts ...store.FilePart) (*Maker, *store.Store, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	file, err := s.AddFile(t.Context(), store.LocalUserID, "not.pdf", 1, parts, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := New(s, f, direct, func(string) int { return 8192 })
	t.Cleanup(m.Shutdown)
	return m, s, file.ID
}

func finish(t *testing.T, s *store.Store, id string) (store.Study, []store.StudyItem) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		x, err := s.GetStudy(t.Context(), store.LocalUserID, id)
		if err != nil {
			t.Fatal(err)
		}
		if x.Status != store.StatusRunning {
			items, err := s.StudyItems(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			return x, items
		}
	}
	t.Fatal("bitmedi")
	return store.Study{}, nil
}

func reply(items ...raw) string {
	out, _ := json.Marshal(map[string]any{"items": items})
	return string(out)
}

func TestOnlyAnswersFoundInTheNoteSurvive(t *testing.T) {
	good := raw{Question: "Fotosentez nedir?", Answer: "Işık enerjisinin kimyasal enerjiye çevrilmesi", Quote: "fotosentez bitkilerin ışık enerjisini KİMYASAL enerjiye çevirmesidir"}
	f := &fake{answer: func(n int, _ string) (string, error) {
		if n > 1 {
			return reply(good), nil // aynı soru yeniden gelirse eklenmez
		}
		return reply(good,
			raw{Question: "Uydurma alıntı?", Answer: "Işık", Quote: "Klorofil yeşil rengi verir ve ışığı soğurur."},
			raw{Question: "Hangi yıl?", Answer: "1789'da ışık", Quote: "İlk kez 1779'da Jan Ingenhousz"},
			raw{Question: "İlgisiz cevap?", Answer: "Mitokondri", Quote: "İlk kez 1779'da Jan Ingenhousz"},
			raw{Question: "Kısa alıntı?", Answer: "ışık", Quote: "ışık"},
			raw{Question: "Kim gösterdi?", Answer: "Jan Ingenhousz", Quote: "Jan Ingenhousz ışığın gerekli olduğunu gösterdi"}), nil
	}}
	m, s, file := setup(t, f, store.FilePart{Label: "sayfa 1", Text: "Giriş yazısı burada."}, store.FilePart{Label: "sayfa 2", Text: note})
	x, err := m.Start(t.Context(), store.LocalUserID, file, "cards", "m", 6)
	if err != nil {
		t.Fatal(err)
	}
	x, items := finish(t, s, x.ID)
	if x.Status != store.StatusComplete || len(items) != 2 || x.Dropped != 4 {
		t.Fatal(x, items)
	}
	first := items[0]
	if first.Part != 1 || first.Label != "sayfa 2" || !strings.HasPrefix(first.Quote, "Fotosentez, bitkilerin") || !strings.HasSuffix(first.Quote, "çevir-\nmesidir.") || !strings.Contains(note, first.Quote) {
		t.Fatalf("%+v", first)
	}
	if len(f.asked) != 2 || !strings.Contains(f.asked[1].Messages[1].Content, "Kim gösterdi?") {
		t.Fatal("eksik için yeniden sorulmadı ya da eldekiler söylenmedi")
	}
}

func TestQuestionsHaveFourChoicesInMixedOrder(t *testing.T) {
	f := &fake{}
	f.answer = func(n int, _ string) (string, error) {
		var out []raw
		for i := range 10 {
			out = append(out, raw{Question: fmt.Sprintf("Soru %d-%d?", n, i), Answer: "Jan Ingenhousz", Wrong: []string{"a", "b", "c"}, Quote: "Jan Ingenhousz ışığın gerekli"})
		}
		out[3].Wrong = []string{"jan ingenhousz", "b", "c"} // doğru cevap iki kez
		return reply(out...), nil
	}
	m, s, file := setup(t, f, store.FilePart{Label: "1", Text: note})
	x, err := m.Start(t.Context(), store.LocalUserID, file, "questions", "m", 25)
	if err != nil {
		t.Fatal(err)
	}
	_, items := finish(t, s, x.ID)
	if len(items) != 25 {
		t.Fatal(len(items))
	}
	places := map[int]bool{}
	for _, x := range items {
		if len(x.Options) != 4 || !slices.Contains(x.Options, x.Answer) {
			t.Fatal(x)
		}
		places[slices.Index(x.Options, x.Answer)] = true
	}
	if len(places) < 3 {
		t.Fatal("doğru şık hep aynı yerde", places)
	}
}

func TestLongNoteIsCoveredEvenly(t *testing.T) {
	var parts []store.FilePart
	for i := range 40 {
		parts = append(parts, store.FilePart{Label: fmt.Sprint("sayfa ", i+1), Text: fmt.Sprintf("Bölüm%d konusu budur işte. ", i) + strings.Repeat("dolgu metni ", 380)})
	}
	f := &fake{answer: func(n int, prompt string) (string, error) {
		_, rest, _ := strings.Cut(prompt, "Bölüm")
		number, _, _ := strings.Cut(rest, " ")
		return reply(raw{Question: "Konu " + number + "?", Answer: "Bölüm" + number, Quote: "Bölüm" + number + " konusu budur işte."}), nil
	}}
	m, s, file := setup(t, f, parts...)
	x, _ := m.Start(t.Context(), store.LocalUserID, file, "cards", "m", 5)
	_, items := finish(t, s, x.ID)
	if len(items) != 5 || items[0].Part != 0 || items[4].Part < 30 || !slices.IsSortedFunc(items, func(a, b store.StudyItem) int { return a.Part - b.Part }) {
		t.Fatal(items)
	}
	// Özet notun bütününü okur.
	f.asked = nil
	x, err := m.Start(t.Context(), store.LocalUserID, file, "summary", "m", 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, items = finish(t, s, x.ID); len(items) != 40 {
		t.Fatal(len(items))
	}
	for _, r := range f.asked {
		if len([]rune(r.Messages[1].Content)) > 7000 {
			t.Fatal("soru bağlama sığmaz")
		}
	}
}

func TestBrokenAnswerFailureAndCancel(t *testing.T) {
	stop := make(chan struct{})
	f := &fake{answer: func(int, string) (string, error) { return `{"items":[{"quest`, nil }}
	m, s, file := setup(t, f, store.FilePart{Label: "1", Text: note})
	start := func() store.Study {
		x, err := m.Start(t.Context(), store.LocalUserID, file, "cards", "m", 5)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	if x, _ := finish(t, s, start().ID); x.Status != store.StatusFailed || x.ErrorCode != "study_empty" {
		t.Fatal(x)
	}
	f.answer = func(int, string) (string, error) { return "", engine.ErrUnavailable }
	if x, _ := finish(t, s, start().ID); x.Status != store.StatusFailed || x.ErrorCode != "engine_unavailable" {
		t.Fatal(x)
	}
	f.answer = func(int, string) (string, error) { <-stop; return "", nil }
	x := start()
	m.Cancel(x.ID)
	close(stop)
	if x, _ := finish(t, s, x.ID); x.Status != store.StatusCancelled {
		t.Fatal(x)
	}
	for _, bad := range []struct {
		kind string
		n    int
	}{{"x", 5}, {"cards", 0}, {"cards", 41}} {
		if _, err := m.Start(t.Context(), store.LocalUserID, file, bad.kind, "m", bad.n); !errors.Is(err, ErrInput) {
			t.Fatal(bad, err)
		}
	}
	if _, err := m.Start(t.Context(), "baska", file, "cards", "m", 5); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}
