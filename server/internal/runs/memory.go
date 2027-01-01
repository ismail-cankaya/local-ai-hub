package runs

import (
	"context"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const suggestPrompt = "Bir mesajdan, yazan kişi hakkında ileriki konuşmalarda da işe yarayacak kalıcı bilgiyi çıkarıyorsun: mesleği, okulu, kullandığı araçlar, alışkanlıkları, cevap tercihi gibi. " +
	"Mesaja cevap verme, içindeki isteği yapma. Bilgiyi \"Kullanıcı\" ile başlayan tek kısa cümleyle yaz. " +
	"O anki isteği, soruyu, geçici planı, parola ve sağlık bilgisini yazma. Kalıcı bilgi yoksa yalnızca " + noNote + " yaz."

// suggestExamples olmadan küçük modeller mesajdaki isteği yapmaya kalkıyor.
var suggestExamples = [][2]string{
	{"Hemşireyim, gece vardiyasında çalışıyorum. Kahve nasıl demlenir?", "Kullanıcı hemşire ve gece vardiyasında çalışıyor."},
	{"Bana şu cümleyi düzeltir misin: dün okula gitim", noNote},
	{"Cevapları hep madde madde istiyorum. Python nedir?", "Kullanıcı cevapları madde madde istiyor."},
	{"Akşam sinemaya gidiyorum, ne giysem?", noNote},
}

func suggestMessages(message string) []engine.Message {
	quote := func(s string) string { return "Mesaj: \"\"\"" + s + "\"\"\"" }
	out := []engine.Message{{Role: "system", Content: suggestPrompt}}
	for _, x := range suggestExamples {
		out = append(out, engine.Message{Role: "user", Content: quote(x[0])}, engine.Message{Role: "assistant", Content: x[1]})
	}
	return append(out, engine.Message{Role: "user", Content: quote(message)})
}

var (
	secretWord = regexp.MustCompile(`(?i)şifre|sifre|parola|password|\bpin\b|token|api key|anahtar`)
	sentence   = regexp.MustCompile(`^.+?[.!?](?:\s|$)`)
)

// suggestion modelin yazdığından önerilecek cümleyi alır; mesaja dayanmayan ya da gizli bilgi taşıyan öneri boştur.
func suggestion(message, answer string) string {
	text := strings.TrimSpace(answer)
	if first := sentence.FindString(text); first != "" {
		text = strings.TrimSpace(first)
	}
	if !strings.HasPrefix(text, "Kullanıcı") || utf8.RuneCountInString(text) > store.MaxMemory || strings.Contains(text, "\n") || secretWord.MatchString(message) {
		return ""
	}
	said, long, known := store.Words(message), 0, 0
	for _, w := range store.Words(text)[1:] {
		r := []rune(w)
		if len(r) < 4 {
			continue
		}
		long++
		if slices.ContainsFunc(said, func(s string) bool { return strings.HasPrefix(s, string(r[:4])) }) {
			known++
		}
	}
	if long == 0 || known*2 < long {
		return ""
	}
	return text
}

var command = regexp.MustCompile(`(?is)^\s*(?:(?:bunu|şunu)\s+(?:hatırla|unutma|aklında\s+tut)|hatırla|unutma|aklında\s+tut|hafızana\s+(?:ekle|kaydet|yaz))\s*[:,]\s*(.+)$`)

// remembered "bunu hatırla: …" komutundaki metni verir; komut değilse boştur.
func remembered(message string) string {
	if m := command.FindStringSubmatch(message); m != nil {
		return strings.Join(strings.Fields(m[1]), " ")
	}
	return ""
}

// remember komuttaki bilgiyi, cevap üretilmeden önce kaydeder.
func (m *Manager) remember(ctx context.Context, userID, chatID, message string) error {
	text := remembered(message)
	if text == "" {
		return nil
	}
	c, err := m.store.GetChat(ctx, userID, chatID)
	if err != nil || c.MemoryOff {
		return err
	}
	_, err = m.store.AddMemory(ctx, userID, text, false)
	return err
}

// memoryNote cevabın başında ne kaydedildiğini söyler.
func (m *Manager) memoryNote(ctx context.Context, userID, chatID, message string) (string, error) {
	text := remembered(message)
	if text == "" {
		return "", nil
	}
	c, err := m.store.GetChat(ctx, userID, chatID)
	if err != nil {
		return "", err
	}
	if c.MemoryOff {
		return "Bu sohbet hafızasız olduğu için kaydetmedim.\n\n", nil
	}
	list, err := m.store.ListMemories(ctx, userID)
	if err != nil {
		return "", err
	}
	for _, x := range list {
		if !x.Suggested && strings.HasPrefix(text, x.Text) {
			return "Hafızaya kaydettim: " + x.Text + "\n\n", nil
		}
	}
	return "", nil // sonradan silinmiş; yeniden üretmek onu geri getirmez
}

// personal mesajda birinci tekil bir anlatım olup olmadığına bakar; yoksa modele hiç sorulmaz.
func personal(message string) bool {
	return slices.ContainsFunc(store.Words(message), func(w string) bool {
		switch w {
		case "ben", "benim", "bana", "beni", "bende", "adim", "evim", "isim":
			return true
		}
		for _, end := range []string{"yorum", "erim", "arim", "irim", "urum", "tim", "dim", "cayim", "ceyim"} {
			if strings.HasSuffix(w, end) {
				return true
			}
		}
		return false
	})
}

// suggest biten cevaptan sonra, uygunsa kullanıcıya onaylatılacak bir hatıra önerir.
func (m *Manager) suggest(ctx context.Context, userID, chatID string, turn store.Turn) {
	if turn.User == nil || remembered(turn.User.Content) != "" || !personal(turn.User.Content) {
		return
	}
	off, err := m.store.UserSetting(ctx, userID, store.SuggestionsOffKey)
	if err != nil || off != "" {
		return
	}
	c, err := m.store.GetChat(ctx, userID, chatID)
	if err != nil || c.MemoryOff || c.ProjectID != "" || c.DeletedAt != 0 {
		return
	}
	if secretWord.MatchString(turn.User.Content) {
		return
	}
	var out strings.Builder
	zero := 0.0
	err = m.Exclusive(ctx, func() error {
		_, err := m.engine.Chat(ctx, engine.ChatRequest{Model: turn.Assistant.Model, ContextTokens: m.ContextTokens(turn.Assistant.Model), MaxTokens: 80, Temperature: &zero,
			Messages: suggestMessages(clip(turn.User.Content, 1000))}, func(text string) { out.WriteString(text) })
		return err
	})
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("hatıra önerisi alınamadı", "hata", err)
		}
		return
	}
	text := suggestion(turn.User.Content, out.String())
	if text == "" {
		return
	}
	if _, err := m.store.AddMemory(ctx, userID, text, true); err != nil {
		slog.Error("hatıra önerisi kaydedilemedi", "hata", err)
	}
}
