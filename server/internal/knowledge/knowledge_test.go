package knowledge

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var ctx = context.Background()

// fakeEngine gömme modelini taklit eder: anlamdaşlar aynı yöne bakar.
type fakeEngine struct {
	models []engine.Model
	err    error
	calls  int
}

func (e *fakeEngine) Models(context.Context) ([]engine.Model, error) { return e.models, nil }
func (e *fakeEngine) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	if e.err != nil {
		return nil, e.err
	}
	e.calls += len(texts)
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := []float32{0.1, 0.1, 0.1}
		if strings.Contains(t, "otomobil") || strings.Contains(t, "araba") {
			v[0] = 9
		}
		if strings.Contains(t, "kedi") {
			v[1] = 9
		}
		out[i] = v
	}
	return out, nil
}

func setup(t *testing.T, e *fakeEngine, folder string) (*Index, *store.Store, store.Collection) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	x := New(s, e, func(_ context.Context, fn func() error) error { return fn() })
	c, err := s.AddCollection(ctx, store.LocalUserID, "Notlar", folder)
	if err != nil {
		t.Fatal(err)
	}
	x.Sync(ctx)
	return x, s, c
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func search(t *testing.T, x *Index, c store.Collection, q string) []store.PartHit {
	t.Helper()
	hits, err := x.Search(ctx, store.LocalUserID, []string{c.ID}, q)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func TestThirtyQuestionsFindTheRightPartInTopFive(t *testing.T) {
	x, _, c := setup(t, &fakeEngine{}, "testdata/notlar")
	raw, err := os.ReadFile("testdata/sorular.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 30 {
		t.Fatalf("%d soru", len(lines))
	}
	for _, line := range lines {
		q, want, _ := strings.Cut(line, "|")
		found := false
		hits := search(t, x, c, q)
		for _, h := range hits[:min(5, len(hits))] {
			found = found || strings.Contains(h.Text, want)
		}
		if !found {
			t.Errorf("%q ilk beşte yok (%d parça)", q, len(hits))
		}
	}
}

func TestUnrelatedQuestionFindsNothing(t *testing.T) {
	x, _, c := setup(t, &fakeEngine{}, "testdata/notlar")
	if hits := search(t, x, c, "Jüpiter'in uyduları hangileri?"); len(hits) != 0 {
		t.Fatalf("%+v", hits)
	}
}

func TestFolderChangesReachTheIndex(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", "Toplantı salı günü")
	write(t, dir, "alt/b.md", "Bütçe kırk lira")
	write(t, dir, ".git/gizli.md", "Toplantı gizli")
	write(t, dir, "resim.png", "Toplantı")
	x, s, c := setup(t, &fakeEngine{}, dir)
	if hits := search(t, x, c, "toplantılar"); len(hits) != 1 || hits[0].Name != "a.md" {
		t.Fatalf("%+v", hits)
	}
	write(t, dir, "a.md", "Toplantı perşembeye ertelendi")
	if err := os.Remove(filepath.Join(dir, "alt", "b.md")); err != nil {
		t.Fatal(err)
	}
	x.Sync(ctx)
	if hits := search(t, x, c, "toplantı"); len(hits) != 1 || !strings.Contains(hits[0].Text, "perşembe") {
		t.Fatalf("%+v", hits)
	}
	if hits := search(t, x, c, "bütçe"); len(hits) != 0 {
		t.Fatalf("silinen dosya duruyor: %+v", hits)
	}
	// Klasöre ulaşılamazsa eldeki dizin korunur.
	if err := os.Rename(dir, dir+"-tasindi"); err != nil {
		t.Fatal(err)
	}
	x.Sync(ctx)
	if hits := search(t, x, c, "toplantı"); len(hits) != 1 {
		t.Fatalf("%+v", hits)
	}
	list, _ := s.ListCollections(ctx, store.LocalUserID)
	if list[0].ErrorCode != "folder_missing" {
		t.Fatalf("%+v", list[0])
	}
	_ = os.Rename(dir+"-tasindi", dir)
}

func TestUnreadableFileIsListedWithItsReason(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "bozuk.docx", "zip değil")
	_, s, c := setup(t, &fakeEngine{}, dir)
	items, err := s.ListItems(ctx, store.LocalUserID, c.ID)
	if err != nil || len(items) != 1 || items[0].ErrorCode != "file_broken" {
		t.Fatalf("%+v %v", items, err)
	}
}

func TestMeaningSearchFindsOtherWords(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", "Yeni otomobil geldi")
	write(t, dir, "b.md", "Bizim kedi uyuyor")
	e := &fakeEngine{models: []engine.Model{{Name: "sohbet"}, {Name: "gomme", Embedding: true}}}
	x, s, c := setup(t, e, dir)
	if hits := search(t, x, c, "araba"); len(hits) == 0 || hits[0].Name != "a.md" {
		t.Fatalf("%+v", hits)
	}
	before := e.calls
	x.Sync(ctx)
	if e.calls != before {
		t.Fatal("değişmeyen parça yeniden gömüldü")
	}
	if list, _ := s.ListCollections(ctx, store.LocalUserID); list[0].Embedded != 2 || list[0].Parts != 2 {
		t.Fatalf("%+v", list[0])
	}
	// Gömme bozulursa kelime araması sürer.
	e.err = errors.New("motor yok")
	if hits := search(t, x, c, "kedi"); len(hits) != 1 {
		t.Fatalf("%+v", hits)
	}
}

func TestCosineOfStoredVectors(t *testing.T) {
	v := normalize([]float32{3, 4})
	if math.Abs(float64(v[0])-0.6) > 1e-6 || normalize([]float32{0, 0})[0] != 0 {
		t.Fatalf("%v", v)
	}
}
