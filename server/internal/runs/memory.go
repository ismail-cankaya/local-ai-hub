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

const suggestPrompt = "Kullanıcının mesajında, sonraki konuşmalarda da işe yarayacak kalıcı bir kişisel bilgi ya da tercih varsa onu tek kısa cümleyle yaz, örneğin: " +
	"Kullanıcı kısa cevapları sever. Geçici istekleri, soruları, parola ve sağlık bilgisini yazma. Böyle bir bilgi yoksa yalnızca " + noNote + " yaz."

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
	var out strings.Builder
	err = m.Exclusive(ctx, func() error {
		_, err := m.engine.Chat(ctx, engine.ChatRequest{Model: turn.Assistant.Model, ContextTokens: m.opts.ContextTokens, MaxTokens: 80, Messages: []engine.Message{
			{Role: "system", Content: suggestPrompt}, {Role: "user", Content: clip(turn.User.Content, 1000)},
		}}, func(text string) { out.WriteString(text) })
		return err
	})
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("hatıra önerisi alınamadı", "hata", err)
		}
		return
	}
	text := strings.TrimSpace(out.String())
	if n := utf8.RuneCountInString(text); n < 4 || n > store.MaxMemory || strings.Contains(text, "\n") || strings.HasPrefix(text, noNote) {
		return
	}
	if _, err := m.store.AddMemory(ctx, userID, text, true); err != nil {
		slog.Error("hatıra önerisi kaydedilemedi", "hata", err)
	}
}
