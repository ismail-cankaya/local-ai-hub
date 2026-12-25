package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

var ctx = context.Background()

// brain plan, denetim, adım ve rapor sorularını ayırıp cevaplayan sahte motordur.
type brain struct {
	engine.Engine
	mu     sync.Mutex
	asked  []string // sohbete giden sorular
	block  string   // bunu içeren soru kesilene kadar bitmez
	reason error
	calls  bool // adımlarda araç çağırır
}

func (b *brain) Models(context.Context) ([]engine.Model, error) {
	return []engine.Model{{Name: "m", Tools: true}}, nil
}

func (b *brain) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	last := r.Messages[len(r.Messages)-1]
	b.mu.Lock()
	block, reason, calls := b.block, b.reason, b.calls
	b.mu.Unlock()
	if reason != nil {
		return engine.Result{}, reason
	}
	if r.Format != nil {
		if strings.Contains(string(r.Format), "unsupported") {
			on(`{"unsupported":[2]}`)
		} else {
			on(`{"steps":["Bir şeyi bul","İkinci  şeyi\n bul",""]}`)
		}
		return engine.Result{}, nil
	}
	if last.Role == "tool" {
		on("Kaynak böyle diyor [1]. Bu da hayalî [7].")
		return engine.Result{}, nil
	}
	b.mu.Lock()
	b.asked = append(b.asked, last.Content)
	b.mu.Unlock()
	if block != "" && strings.Contains(last.Content, block) {
		on("yarım")
		<-ctx.Done()
		return engine.Result{}, ctx.Err()
	}
	if strings.Contains(last.Content, "görevin sonucunu yaz") {
		on("Birinci doğru [1]. İkinci yanlış [1]. Kaynaksız cümle.")
		return engine.Result{}, nil
	}
	if calls {
		return engine.Result{Calls: []engine.ToolCall{{Name: "bul", Arguments: json.RawMessage(`{"n":` + string(rune('0'+len(b.asked))) + `}`)}}}, nil
	}
	on("adım cevabı")
	return engine.Result{}, nil
}

func (b *brain) set(f func()) { b.mu.Lock(); defer b.mu.Unlock(); f() }

func (b *brain) count(part string) (n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, q := range b.asked {
		if strings.Contains(q, part) {
			n++
		}
	}
	return n
}

type world struct {
	*testing.T
	path string
	b    *brain
	st   *store.Store
	r    *runs.Manager
	m    *Manager
}

func start(t *testing.T) *world {
	t.Helper()
	w := &world{T: t, path: filepath.Join(t.TempDir(), "hub.db"), b: &brain{}}
	w.open()
	t.Cleanup(w.close)
	return w
}

func (w *world) open() {
	w.Helper()
	var err error
	if w.st, err = store.Open(w.path); err != nil {
		w.Fatal(err)
	}
	if err := w.st.InterruptRunning(ctx); err != nil {
		w.Fatal(err)
	}
	box := tools.NewBox(w.st, tools.Tool{Name: "bul", Level: tools.Read, Parameters: json.RawMessage(`{}`), Run: func(context.Context, tools.Call) (tools.Result, error) {
		return tools.Result{Sources: []store.Source{{Name: "Kitap", Label: "s. 1", Text: "gerçek"}}}, nil
	}})
	w.r = runs.New(w.st, w.b, runs.Options{ContextTokens: 8192, FlushEvery: time.Millisecond, Tools: box})
	w.m = NewManager(w.st, w.r, w.b, Options{Tools: box, RetryIn: 5 * time.Millisecond})
}

func (w *world) close() { w.m.Shutdown(); w.r.Shutdown(); w.st.Close() }

func (w *world) create(askPlan bool, calls int) store.Job {
	w.Helper()
	j, err := w.m.Create(ctx, store.LocalUserID, New{Goal: "Büyük iş", Model: "m", AskPlan: askPlan, Minutes: 10, Calls: calls})
	if err != nil {
		w.Fatal(err)
	}
	return j
}

func (w *world) until(id, status string) store.Job {
	w.Helper()
	var j store.Job
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(3 * time.Millisecond) {
		var err error
		if j, err = w.st.Job(ctx, store.LocalUserID, id); err != nil {
			w.Fatal(err)
		}
		if j.Status == status && !w.m.Active() || j.Status == status && status == store.JobRunning {
			return j
		}
	}
	w.Fatalf("%s olmadı: %+v", status, j)
	return j
}

func (w *world) decide(id, action string, steps ...string) {
	w.Helper()
	if _, err := w.m.Decide(ctx, store.LocalUserID, id, action, steps); err != nil {
		w.Fatal(action, err)
	}
}

func TestPlanIsApprovedThenStepsRunAndReportIsChecked(t *testing.T) {
	w := start(t)
	w.b.calls = true
	j := w.until(w.create(true, 50).ID, store.JobWaitingPlan)
	if len(j.Steps) != 2 || j.Steps[1].Title != "İkinci şeyi bul" || w.b.count("") != 0 {
		t.Fatalf("%+v", j.Steps)
	}
	w.decide(j.ID, Approve, "Yalnız bunu yap")
	j = w.until(j.ID, store.JobComplete)
	if len(j.Steps) != 1 || j.Steps[0].Status != "done" || j.Calls != 1 || j.FinishedAt == 0 {
		t.Fatalf("%+v", j)
	}
	var review Review
	if err := json.Unmarshal(j.Review, &review); err != nil || review.Checked != 2 || len(review.Weak) != 1 || review.Weak[0] != "İkinci yanlış." {
		t.Fatalf("%s %v", j.Review, err)
	}
	path, _ := w.st.ActivePath(ctx, store.LocalUserID, j.ChatID)
	report := path[len(path)-1]
	if report.ID != j.ReportID || len(report.Sources) != 1 || report.Sources[0].Name != "Kitap" {
		t.Fatalf("%+v", report)
	}
	last := w.b.asked[len(w.b.asked)-1]
	if !strings.Contains(last, "böyle diyor [1]") || strings.Contains(last, "[7]") {
		t.Fatal(last)
	}
	list, _, err := w.st.NotificationsAfter(ctx, store.LocalUserID, 0)
	if err != nil || len(list) != 2 || list[0].Status != store.StatusWaiting || list[1].Status != store.StatusComplete || list[1].Title != "Büyük iş" {
		t.Fatalf("%+v %v", list, err)
	}
}

func TestJobSurvivesRestart(t *testing.T) {
	w := start(t)
	w.b.block = "2. adımı yap"
	id := w.create(false, 50).ID
	for w.b.count("2. adımı yap") == 0 {
		time.Sleep(3 * time.Millisecond)
	}
	w.close()
	w.b.set(func() { w.b.block = "" })
	w.open()
	if j, _ := w.st.Job(ctx, store.LocalUserID, id); j.Status != store.JobRunning || j.Steps[0].Status != "done" || j.Steps[1].Status != "running" {
		t.Fatalf("%+v", j)
	}
	if err := w.m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	j := w.until(id, store.JobComplete)
	if w.b.count("1. adımı yap") != 1 || w.b.count("2. adımı yap") != 2 {
		t.Fatal("biten adım yinelendi ya da yarım adım atlandı", w.b.asked)
	}
	path, _ := w.st.ActivePath(ctx, store.LocalUserID, j.ChatID)
	if len(path) != 6 || path[3].Content != "adım cevabı" {
		t.Fatalf("%d %+v", len(path), path[3])
	}
}

func TestLimitAsksBeforeGoingOn(t *testing.T) {
	w := start(t)
	w.b.calls = true
	j := w.until(w.create(false, 1).ID, store.JobPaused)
	if j.Reason != "calls" || j.Steps[0].Status != "done" || j.Steps[1].Status != "pending" {
		t.Fatalf("%+v", j)
	}
	w.decide(j.ID, Continue)
	if j = w.until(j.ID, store.JobComplete); j.LimitCalls != 2 {
		t.Fatalf("%+v", j)
	}

	j = w.until(w.create(false, 1).ID, store.JobPaused)
	before := w.b.count("adımı yap")
	w.decide(j.ID, Finish)
	if w.until(j.ID, store.JobComplete); w.b.count("adımı yap") != before {
		t.Fatal("elindekiyle bitirmedi")
	}

	j = w.until(w.create(false, 50).ID, store.JobComplete)
	if err := w.st.SpendJob(ctx, j.ID, 11*60_000); err != nil {
		t.Fatal(err)
	}
	if _, err := w.m.Decide(ctx, store.LocalUserID, j.ID, Continue, nil); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
}

func TestStopAndCancel(t *testing.T) {
	w := start(t)
	w.b.block = "1. adımı yap"
	id := w.create(false, 50).ID
	for w.b.count("1. adımı yap") == 0 {
		time.Sleep(3 * time.Millisecond)
	}
	path, _ := w.st.ActivePath(ctx, store.LocalUserID, w.until(id, store.JobRunning).ChatID)
	w.r.Cancel(path[len(path)-1].RunID) // sohbetteki "Durdur"
	if j := w.until(id, store.JobPaused); j.Reason != "stopped" {
		t.Fatalf("%+v", j)
	}
	w.decide(id, Continue)
	for w.b.count("1. adımı yap") == 1 {
		time.Sleep(3 * time.Millisecond)
	}
	w.decide(id, Cancel)
	if j := w.until(id, store.JobCancelled); j.FinishedAt == 0 || w.r.Active() {
		t.Fatalf("%+v", j)
	}
	if _, err := w.m.Decide(ctx, store.LocalUserID, id, Cancel, nil); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
}

func TestEngineComingUpLateDoesNotFailTheJob(t *testing.T) {
	w := start(t)
	w.b.reason = engine.ErrUnavailable
	id := w.create(false, 50).ID
	time.Sleep(8 * time.Millisecond)
	w.b.set(func() { w.b.reason = nil })
	w.until(id, store.JobComplete)

	w.b.set(func() { w.b.reason = engine.ErrModelNotFound })
	if j := w.until(w.create(false, 50).ID, store.JobFailed); j.Reason != "model_not_found" {
		t.Fatalf("%+v", j)
	}
}

func TestSentences(t *testing.T) {
	got := sentences("# Başlık\nBir. [1] İki [2]. Üç!\n- dört [3]")
	want := []string{"Başlık", "Bir. [1]", "İki [2].", "Üç!", "dört [3]"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}
