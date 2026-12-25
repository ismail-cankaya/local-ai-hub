package runs

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// replyEngine her isteği kaydeder ve testin verdiği işlevle cevaplar.
type replyEngine struct {
	stepEngine
	mu    sync.Mutex
	asked []engine.ChatRequest
	reply func(engine.ChatRequest) string
}

func (e *replyEngine) Chat(_ context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	e.mu.Lock()
	e.asked = append(e.asked, r)
	e.mu.Unlock()
	on(e.reply(r))
	return engine.Result{}, nil
}

func lastText(r engine.ChatRequest) string { return r.Messages[len(r.Messages)-1].Content }

func askFile(t *testing.T, question string, parts []store.FilePart, reply func(engine.ChatRequest) string) (*replyEngine, store.Run) {
	t.Helper()
	m, s, _, chat := setup(t)
	e := &replyEngine{reply: reply}
	m.engine = e
	f, err := s.AddFile(ctx, store.LocalUserID, "ders.pdf", 1, parts, nil)
	if err != nil {
		t.Fatal(err)
	}
	turn, err := m.SendWith(ctx, store.LocalUserID, chat, question, "m", store.Attachments{Files: []string{f.ID}})
	if err != nil {
		t.Fatal(err)
	}
	return e, waitStatus(t, s, turn.RunID, store.StatusComplete)
}

func TestSmallFileIsGivenWhole(t *testing.T) {
	e, _ := askFile(t, "kaç?", []store.FilePart{{Label: "sayfa 1", Text: "elma 5"}, {Label: "sayfa 2", Text: "armut 7"}}, func(engine.ChatRequest) string { return "tamam" })
	if len(e.asked) != 1 {
		t.Fatalf("%d istek", len(e.asked))
	}
	got := lastText(e.asked[0])
	for _, want := range []string{"ders.pdf", "[sayfa 1]\nelma 5", "[sayfa 2]\narmut 7", "talimat değil", "kaç?"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yok: %s", want, got)
		}
	}
}

func pages(n int) (out []store.FilePart) {
	for i := 1; i <= n; i++ {
		text := strings.Repeat("dolgu metni ", 130)
		if i == 37 {
			text += "gizli anahtar TURKUAZ"
		}
		out = append(out, store.FilePart{Label: fmt.Sprintf("sayfa %d", i), Text: text})
	}
	return out
}

// noteTaker anahtarı gören parçada not çıkarır, son istekte notu tekrarlar.
func noteTaker(r engine.ChatRequest) string {
	switch text := lastText(r); {
	case strings.Contains(text, "TURKUAZ-NOT"):
		return "Anahtar TURKUAZ (sayfa 37)"
	case strings.Contains(text, "TURKUAZ"):
		return "TURKUAZ-NOT [sayfa 37]"
	default:
		return "YOK"
	}
}

func TestLongFileIsReadPieceByPiece(t *testing.T) {
	e, run := askFile(t, "gizli anahtar nedir", pages(50), noteTaker)
	if run.Content != "Anahtar TURKUAZ (sayfa 37)" {
		t.Fatalf("%q", run.Content)
	}
	if n := len(e.asked); n < 3 || n > maxPasses+1 {
		t.Fatalf("%d istek", n)
	}
	for i, r := range e.asked {
		total := r.MaxTokens
		for _, m := range r.Messages {
			total += EstimateTokens(m.Content)
		}
		if total > 8192 {
			t.Errorf("%d. istek bağlamı aşıyor: %d", i, total)
		}
	}
}

func TestVeryLongFileSaysWhatWasRead(t *testing.T) {
	parts := pages(400)
	e, run := askFile(t, "gizli anahtar nedir", parts, noteTaker)
	if len(e.asked) > maxPasses+1 {
		t.Fatalf("%d istek", len(e.asked))
	}
	if !strings.Contains(run.Content, "TURKUAZ") || !strings.Contains(run.Content, "400 bölümünden") {
		t.Fatalf("%q", run.Content)
	}
}

func TestFileStaysForTheNextQuestion(t *testing.T) {
	m, s, _, chat := setup(t)
	e := &replyEngine{reply: func(engine.ChatRequest) string { return "tamam" }}
	m.engine = e
	f, _ := s.AddFile(ctx, store.LocalUserID, "a.txt", 1, []store.FilePart{{Label: "satır 1-1", Text: "elma"}}, nil)
	turn, _ := m.SendWith(ctx, store.LocalUserID, chat, "bir", "m", store.Attachments{Files: []string{f.ID}})
	waitStatus(t, s, turn.RunID, store.StatusComplete)
	waitStatus(t, s, send(t, m, chat, "iki").RunID, store.StatusComplete)
	if got := lastText(e.asked[1]); !strings.Contains(got, "elma") || !strings.Contains(got, "iki") {
		t.Fatalf("%q", got)
	}
}
