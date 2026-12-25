package runs

import (
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestInstructionsReachTheModelAndCountAgainstTheContext(t *testing.T) {
	path := []store.Message{{Role: "user", Content: strings.Repeat("a", 3000)}, {Role: "assistant", Content: strings.Repeat("b", 3000)}, {Role: "user", Content: "son soru"}}
	out, _ := buildContext(path, "", 8192, nil)
	if len(out) != 4 {
		t.Fatalf("%d", len(out))
	}
	long := strings.Repeat("c", 10000)
	out, _ = buildContext(path, long, 8192, nil)
	if !strings.HasSuffix(out[0].Content, long) || len(out) != 2 || out[1].Content != "son soru" {
		t.Fatalf("talimat bağlamdan düşülmedi: %d mesaj", len(out))
	}
	if fits(strings.Repeat("a", 8000), long, 8192) {
		t.Fatal("talimatla birlikte sığmayan mesaj kabul edildi")
	}
}

func TestSpokenQuestionAsksForSpeakableAnswer(t *testing.T) {
	m, s, e, chatID := setup(t)
	turn, err := m.SendWith(ctx, store.LocalUserID, chatID, "merhaba", "m", store.Attachments{Spoken: true})
	if err != nil {
		t.Fatal(err)
	}
	close(e.parts)
	m.wg.Wait()
	if system := e.last.Messages[0].Content; !strings.Contains(system, "yüksek sesle") {
		t.Fatal(system)
	}
	if path, _ := s.PathTo(ctx, store.LocalUserID, chatID, turn.Assistant.ID); path[0].Content != "merhaba" {
		t.Fatal("talimat mesaja karıştı")
	}
}
