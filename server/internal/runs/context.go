package runs

import (
	"unicode/utf8"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// replyReserve bağlamın cevaba ayrılan en küçük bölümüdür.
const replyReserve = 2048

const systemPrompt = "Sen kullanıcının kendi bilgisayarında çalışan yardımcı bir asistansın. " +
	"Kullanıcı hangi dilde yazarsa o dilde, açık ve doğru cevap ver. Emin olmadığın şeyi uydurma, bilmediğini söyle."

// estimateTokens bilerek yüksek tahmin eder; Türkçede bir parça yaklaşık 2,5 karakterdir.
func estimateTokens(s string) int { return utf8.RuneCountInString(s)*2/5 + 8 }

func systemText(instructions string) string {
	if instructions == "" {
		return systemPrompt
	}
	return systemPrompt + "\n\n" + instructions
}

func fits(content, instructions string, contextTokens int) bool {
	return estimateTokens(systemText(instructions))+estimateTokens(content) <= contextTokens-replyReserve
}

// buildContext en yeni mesajlardan başlayıp sığanı alır ve cevap için kalan yeri döner.
func buildContext(path []store.Message, instructions string, contextTokens int) ([]engine.Message, int) {
	system := systemText(instructions)
	used := estimateTokens(system)
	start := len(path)
	for i := len(path) - 1; i >= 0; i-- {
		cost := 0
		if path[i].Content != "" {
			cost = estimateTokens(path[i].Content)
		}
		if used+cost > contextTokens-replyReserve {
			break
		}
		used += cost
		start = i
	}
	for start < len(path) && path[start].Role != "user" {
		used -= estimateTokens(path[start].Content)
		start++
	}
	out := []engine.Message{{Role: "system", Content: system}}
	for _, m := range path[start:] {
		if m.Content != "" {
			out = append(out, engine.Message{Role: m.Role, Content: m.Content})
		}
	}
	return out, max(replyReserve, contextTokens-used)
}
