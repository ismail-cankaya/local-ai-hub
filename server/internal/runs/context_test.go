package runs

import (
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// Bağlamı büyütülen model uzun soruyu kabul eder ve motora aynı uzunluk gider; öteki modeller etkilenmez.
func TestContextLengthFollowsModel(t *testing.T) {
	m, s, e, chat := setup(t)
	long := strings.Repeat("uzun soru ", 3000)
	if _, err := m.Send(ctx, store.LocalUserID, chat, long, "m"); err != ErrTooLong {
		t.Fatal(err)
	}
	if err := s.SetContextTokens(ctx, "m", 32768); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Send(ctx, store.LocalUserID, chat, long, "öteki"); err != ErrTooLong {
		t.Fatal(err)
	}
	turn := send(t, m, chat, long)
	close(e.parts)
	waitStatus(t, s, turn.RunID, store.StatusComplete)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.last.ContextTokens != 32768 || e.last.MaxTokens <= 8192 {
		t.Fatal(e.last.ContextTokens, e.last.MaxTokens)
	}
}
