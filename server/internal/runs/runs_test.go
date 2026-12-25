package runs

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var ctx = context.Background()

// stepEngine metni testin verdiği sırayla üretir.
type stepEngine struct {
	parts chan string
	err   error
	res   engine.Result
	mu    sync.Mutex
	last  engine.ChatRequest
}

func (e *stepEngine) Name() string                                   { return "test" }
func (e *stepEngine) Version(context.Context) (string, error)        { return "1", nil }
func (e *stepEngine) Models(context.Context) ([]engine.Model, error) { return nil, nil }
func (e *stepEngine) Chat(ctx context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	e.mu.Lock()
	e.last = r
	e.mu.Unlock()
	for {
		select {
		case p, ok := <-e.parts:
			if !ok {
				return e.res, e.err
			}
			on(p)
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		}
	}
}

func setup(t *testing.T) (*Manager, *store.Store, *stepEngine, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	e := &stepEngine{parts: make(chan string)}
	m := New(s, e, Options{ContextTokens: 8192, FlushEvery: time.Millisecond})
	t.Cleanup(func() { m.Shutdown(); s.Close() })
	c, err := s.CreateChat(ctx, store.LocalUserID, "m")
	if err != nil {
		t.Fatal(err)
	}
	return m, s, e, c.ID
}

func send(t *testing.T, m *Manager, chatID, text string) store.Turn {
	t.Helper()
	turn, err := m.Send(ctx, store.LocalUserID, chatID, text, "m")
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

func waitStatus(t *testing.T, s *store.Store, runID, want string) store.Run {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		r, err := s.GetRun(ctx, store.LocalUserID, runID)
		if err != nil {
			t.Fatal(err)
		}
		if r.Status == want {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("durum %q, beklenen %q", r.Status, want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func collect(sub *Subscription) (text string, done Event) {
	text = sub.Snapshot
	for ev := range sub.Events {
		if ev.Done {
			return text, ev
		}
		text += ev.Text
	}
	return text, Event{}
}

func TestLateSubscriberGetsWholeText(t *testing.T) {
	m, s, e, chat := setup(t)
	turn := send(t, m, chat, "soru")
	e.parts <- "bir "
	e.parts <- "iki "
	first, ok := m.Subscribe(turn.RunID)
	if !ok {
		t.Fatal("üretim bulunamadı")
	}
	first.Close() // sayfa kapandı
	e.parts <- "üç "
	second, _ := m.Subscribe(turn.RunID) // sayfa yeniden açıldı
	defer second.Close()
	go func() { e.parts <- "dört"; close(e.parts) }()
	text, done := collect(second)
	if text != "bir iki üç dört" || done.Status != store.StatusComplete {
		t.Fatalf("metin=%q durum=%q", text, done.Status)
	}
	if r := waitStatus(t, s, turn.RunID, store.StatusComplete); r.Content != text {
		t.Fatalf("kaydedilen: %q", r.Content)
	}
	if _, ok := m.Subscribe(turn.RunID); ok {
		t.Fatal("biten üretim hâlâ açık")
	}
}

func TestCancelKeepsPartialText(t *testing.T) {
	m, s, e, chat := setup(t)
	turn := send(t, m, chat, "soru")
	e.parts <- "yarım"
	if !m.Cancel(turn.RunID) {
		t.Fatal("durdurulamadı")
	}
	if r := waitStatus(t, s, turn.RunID, store.StatusCancelled); r.Content != "yarım" {
		t.Fatalf("metin %q", r.Content)
	}
}

func TestShutdownMarksInterrupted(t *testing.T) {
	m, s, e, chat := setup(t)
	turn := send(t, m, chat, "soru")
	e.parts <- "yarım"
	m.Shutdown()
	r, _ := s.GetRun(ctx, store.LocalUserID, turn.RunID)
	if r.Status != store.StatusInterrupted || r.Content != "yarım" {
		t.Fatalf("%+v", r)
	}
}

func TestProgressIsSavedWhileRunning(t *testing.T) {
	m, s, e, chat := setup(t)
	turn := send(t, m, chat, "soru")
	e.parts <- "a"
	deadline := time.Now().Add(5 * time.Second)
	for {
		if r, _ := s.GetRun(ctx, store.LocalUserID, turn.RunID); r.Content == "a" && r.Status == store.StatusRunning {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("ara kayıt yapılmadı")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestEngineErrorsBecomeCodes(t *testing.T) {
	cases := map[string]error{
		"engine_unavailable": engine.ErrUnavailable, "engine_outdated": engine.ErrOutdated,
		"model_not_found": engine.ErrModelNotFound, "engine_error": errors.New("x"),
	}
	for code, err := range cases {
		m, s, e, chat := setup(t)
		e.err = err
		turn := send(t, m, chat, "soru")
		close(e.parts)
		if r := waitStatus(t, s, turn.RunID, store.StatusFailed); r.ErrorCode != code {
			t.Errorf("%s: %q", code, r.ErrorCode)
		}
	}
}

func TestTruncatedAnswerIsMarked(t *testing.T) {
	m, s, e, chat := setup(t)
	e.res.Truncated = true
	turn := send(t, m, chat, "soru")
	close(e.parts)
	waitStatus(t, s, turn.RunID, store.StatusTruncated)
}

func TestSendRejectsEmptyAndTooLong(t *testing.T) {
	m, _, _, chat := setup(t)
	if _, err := m.Send(ctx, store.LocalUserID, chat, "  \n", "m"); !errors.Is(err, ErrEmpty) {
		t.Errorf("boş: %v", err)
	}
	if _, err := m.Send(ctx, store.LocalUserID, chat, strings.Repeat("a", 50000), "m"); !errors.Is(err, ErrTooLong) {
		t.Errorf("uzun: %v", err)
	}
}

func TestBuildContextKeepsNewestWithinLimit(t *testing.T) {
	path := []store.Message{
		{Role: "user", Content: strings.Repeat("e", 20000)},
		{Role: "assistant", Content: "eski cevap"},
		{Role: "user", Content: "yeni soru"},
		{Role: "assistant", Content: ""}, // başarısız cevap modele gitmez
		{Role: "user", Content: "son soru"},
	}
	msgs, maxTokens := buildContext(path, "", 8192, nil)
	var got []string
	for _, m := range msgs {
		got = append(got, m.Role)
	}
	// Bağlam bir kullanıcı mesajıyla başlar; yalnız kalan eski cevap da atılır.
	if strings.Join(got, ",") != "system,user,user" || msgs[2].Content != "son soru" {
		t.Fatalf("%v", got)
	}
	if maxTokens < replyReserve || maxTokens >= 8192 {
		t.Fatalf("cevap sınırı %d", maxTokens)
	}
}

func TestEngineReceivesHistory(t *testing.T) {
	m, s, e, chat := setup(t)
	turn := send(t, m, chat, "soru")
	close(e.parts)
	waitStatus(t, s, turn.RunID, store.StatusComplete)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.last.ContextTokens != 8192 || len(e.last.Messages) != 2 || e.last.Messages[1].Content != "soru" {
		t.Fatalf("%+v", e.last)
	}
}

func TestSecondChatWaitsForGPU(t *testing.T) {
	m, s, e, first := setup(t)
	c, err := s.CreateChat(ctx, store.LocalUserID, "m")
	if err != nil {
		t.Fatal(err)
	}
	a := send(t, m, first, "bir")
	e.parts <- "a" // ilk üretim kartı aldı
	b := send(t, m, c.ID, "iki")
	sub, _ := m.Subscribe(b.RunID)
	defer sub.Close()
	if !sub.Queued {
		if ev := <-sub.Events; !ev.Queued {
			t.Fatalf("sırada olduğu bildirilmedi: %+v", ev)
		}
	}
	if !m.Busy() {
		t.Error("üretim sürerken boşta göründü")
	}
	m.Cancel(a.RunID)
	waitStatus(t, s, a.RunID, store.StatusCancelled)
	e.parts <- "b"
	for ev := range sub.Events {
		if ev.Text == "b" {
			return
		}
		if ev.Done {
			break
		}
	}
	t.Fatal("sıradaki üretim başlamadı")
}

func TestQueuedRunCanBeCancelled(t *testing.T) {
	m, s, e, first := setup(t)
	c, _ := s.CreateChat(ctx, store.LocalUserID, "m")
	send(t, m, first, "bir")
	e.parts <- "a"
	b := send(t, m, c.ID, "iki")
	m.Cancel(b.RunID)
	waitStatus(t, s, b.RunID, store.StatusCancelled)
}
