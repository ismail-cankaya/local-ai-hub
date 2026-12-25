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

// imageTokens görselin 28×28 piksellik karelerini sayar.
func imageTokens(images []store.Image) (n int) {
	for _, img := range images {
		n += img.Width*img.Height/784 + 8
	}
	return n
}

func messageTokens(m store.Message) int { return estimateTokens(m.Content) + imageTokens(m.Images) }

// buildContext en yeni mesajlardan başlayıp sığanı alır ve cevap için kalan yeri döner.
func buildContext(path []store.Message, instructions string, contextTokens int, load func(store.Image) []byte) ([]engine.Message, int) {
	system := systemText(instructions)
	used := estimateTokens(system)
	start := len(path)
	for i := len(path) - 1; i >= 0; i-- {
		cost := 0
		if path[i].Content != "" {
			cost = messageTokens(path[i])
		}
		if used+cost > contextTokens-replyReserve {
			break
		}
		used += cost
		start = i
	}
	for start < len(path) && path[start].Role != "user" {
		used -= messageTokens(path[start])
		start++
	}
	out := []engine.Message{{Role: "system", Content: system}}
	for _, m := range path[start:] {
		if m.Content != "" {
			msg := engine.Message{Role: m.Role, Content: m.Content}
			for _, img := range m.Images {
				msg.Images = append(msg.Images, load(img))
			}
			out = append(out, msg)
		}
	}
	return out, max(replyReserve, contextTokens-used)
}
