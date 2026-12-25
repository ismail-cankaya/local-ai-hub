package evals

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type scripted struct {
	order []string
	reply func(model, prompt string) (string, error)
	hold  bool
}

func (s *scripted) Exclusive(ctx context.Context, fn func() error) error { return fn() }
func (s *scripted) ContextTokens() int                                   { return 8192 }
func (s *scripted) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	if s.hold {
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	}
	if r.Temperature == nil || *r.Temperature != 0 {
		return engine.Result{}, errors.New("sıcaklık 0 değil")
	}
	s.order = append(s.order, r.Model)
	text, err := s.reply(r.Model, r.Messages[len(r.Messages)-1].Content)
	on(text)
	return engine.Result{OutputTokens: 5, Generation: 100 * time.Millisecond}, err
}

func setup(t *testing.T, s *scripted) *Runner {
	db, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	r := New(s, s, db)
	t.Cleanup(func() { r.Shutdown(); db.Close() })
	return r
}

func wait(t *testing.T, r *Runner) Job {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if j := r.Current(); j != nil && !j.Running {
			return *j
		}
	}
	t.Fatal("bitmedi")
	return Job{}
}

func TestQuestionsAcceptGoodAndRejectBadAnswers(t *testing.T) {
	good := map[string]string{
		"hesap": "204", "adimli-hesap": "29", "siralama": "Cem", "yazim-de": "Ben de seninle geleceğim.",
		"yazim-ki": "Duydum ki yarın gelmeyecekmişsin.", "ek": "Kitabı", "deyim": "Sevinç",
		"ceviri": "Toplantı cuma gününe ertelendi.", "ozet-bilgi": "16.00", "metinde-yok": "Metinde yok",
		"json": "```json\n{\"ad\": \"Zeynep\", \"yas\": 28}\n```", "php": "count()",
	}
	bad := map[string]string{
		"hesap": "2040", "adimli-hesap": "36", "siralama": "Cem değil, Burak", "yazim-de": "Bende seninle geleceğim.",
		"yazim-ki": "Duydumki yarın gelmeyecekmişsin.", "ek": "Kitapı", "deyim": "Korku",
		"ceviri": "Toplantı iptal edildi.", "ozet-bilgi": "20.00", "metinde-yok": "Saat 10'da", "json": "Zeynep 28", "php": "sizeof_array",
	}
	if len(Questions()) != 12 {
		t.Fatalf("%d soru", len(Questions()))
	}
	for _, q := range Questions() {
		if !q.passes(good[q.ID]) {
			t.Errorf("%s: doğru cevap reddedildi", q.ID)
		}
		if q.passes(bad[q.ID]) {
			t.Errorf("%s: yanlış cevap kabul edildi", q.ID)
		}
	}
}

func TestExamGroupsByModelScoresAndPersists(t *testing.T) {
	s := &scripted{reply: func(model, prompt string) (string, error) {
		if model == "iyi" && strings.Contains(prompt, "240 lira") {
			return "204", nil
		}
		return "bilmem", nil
	}}
	r := setup(t, s)
	if err := r.StartExam([]string{"iyi", "zayıf"}); err != nil {
		t.Fatal(err)
	}
	j := wait(t, r)
	if len(j.Answers) != 24 || s.order[0] != "iyi" || s.order[11] != "iyi" || s.order[12] != "zayıf" {
		t.Fatalf("sıra: %v", s.order)
	}
	scores, err := r.Scores(context.Background(), "exam")
	if err != nil || len(scores) != 2 {
		t.Fatalf("%+v %v", scores, err)
	}
	if scores[0].Model != "iyi" || scores[0].Passed != 1 || scores[0].Total != 12 || scores[1].Passed != 0 || scores[0].DurationMS != 1200 {
		t.Fatalf("%+v", scores)
	}
}

func TestCompareIsNotScored(t *testing.T) {
	r := setup(t, &scripted{reply: func(m, p string) (string, error) {
		if m == "bozuk" {
			return "", engine.ErrModelNotFound
		}
		return m + ":" + p, nil
	}})
	if err := r.StartCompare("soru", []string{"a", "bozuk"}); err != nil {
		t.Fatal(err)
	}
	j := wait(t, r)
	if j.Answers[0].Text != "a:soru" || j.Answers[0].Passed != nil || j.Answers[1].ErrorCode != "model_not_found" {
		t.Fatalf("%+v", j.Answers)
	}
	if scores, _ := r.Scores(context.Background(), "exam"); len(scores) != 0 {
		t.Fatalf("kıyaslama puana yazıldı: %+v", scores)
	}
}

func TestCancelledExamIsNotScored(t *testing.T) {
	r := setup(t, &scripted{hold: true})
	_ = r.StartExam([]string{"a"})
	if err := r.StartCompare("x", []string{"a", "b"}); !errors.Is(err, ErrBusy) {
		t.Fatalf("%v", err)
	}
	r.Cancel()
	if j := wait(t, r); !j.Cancelled {
		t.Fatalf("%+v", j)
	}
	if scores, _ := r.Scores(context.Background(), "exam"); len(scores) != 0 {
		t.Fatal("yarım sınama puanlandı")
	}
}

func TestToolQuestionScoring(t *testing.T) {
	call := func(name, args string) engine.ToolCall {
		return engine.ToolCall{Name: name, Arguments: json.RawMessage(args)}
	}
	known := map[string]bool{}
	for _, s := range toolSpecs() {
		known[s.Name] = true
	}
	for _, q := range ToolQuestions() {
		if q.Tool != "" && !known[q.Tool] {
			t.Errorf("%s olmayan bir araç bekliyor: %s", q.ID, q.Tool)
		}
		if q.calls([]engine.ToolCall{call("delete_file", `{"name":"rapor.docx"}`)}) || q.calls(nil) != (q.Tool == "") {
			t.Errorf("%s yanlış puanlanıyor", q.ID)
		}
		if q.ID == "carpma" && (!q.calls([]engine.ToolCall{call("calculate", `{"expression":"3847 * 296"}`)}) || q.calls([]engine.ToolCall{call("calculate", `{"expression":"3847 + 296"}`)})) {
			t.Error("çarpma yanlış puanlanıyor")
		}
	}
}
