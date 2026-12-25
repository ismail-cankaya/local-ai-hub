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
