package runs

import (
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestRememberCommand(t *testing.T) {
	for text, want := range map[string]string{
		"Bunu hatırla: kısa cevap severim":      "kısa cevap severim",
		"şunu aklında tut, kedimin adı Pamuk":   "kedimin adı Pamuk",
		"Hatırla: toplantılar salı":             "toplantılar salı",
		"Hafızana ekle: Ankara'da yaşıyorum":    "Ankara'da yaşıyorum",
		"Dünkü konuyu hatırlıyor musun?":        "",
		"hatırla":                               "",
		"Bana hatırlatma kurmayı anlat: nasıl?": "",
	} {
		if got := remembered(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// Cevaplar gerçek modellerin yazdıklarından alındı.
func TestSuggestionMustComeFromTheMessage(t *testing.T) {
	law := "Ben ikinci sınıf hukuk öğrencisiyim ve sabahları çalışmayı seviyorum. Bana bir çalışma önerisi ver."
	for _, x := range []struct{ message, answer, want string }{
		{law, "Kullanıcı ikinci sınıf hukuk öğrencisi ve sabahları çalışmayı seviyor.", "Kullanıcı ikinci sınıf hukuk öğrencisi ve sabahları çalışmayı seviyor."},
		{law, "Kullanıcı ikinci sınıf hukuk öğrencisi ve sabahları çalışmayı seviyor. Çalışma önerisi: eser seçin.", "Kullanıcı ikinci sınıf hukuk öğrencisi ve sabahları çalışmayı seviyor."},
		{law, "Sabah kahvaltın sonunda 20 dakikalık hukuk konusuyla başla.", ""},
		{"Laravel ile çalışıyorum, örnekleri hep PHP 8 ile ver.", "Kullanıcı hemşire mesleğinde ve gece vardiyasında çalışmaktadır.", ""},
		{"Benim şifrem kedi123, bunu yazma", "Kullanıcı şifresi kedi123 ve bunu yazmamı istiyor.", ""},
		{"Bana bir fıkra anlat", "YOK", ""},
	} {
		if got := suggestion(x.message, x.answer); got != x.want {
			t.Errorf("%q: %q", x.answer, got)
		}
	}
}

func memorySetup(t *testing.T, reply func(engine.ChatRequest) string) (*Manager, *store.Store, *replyEngine, string) {
	t.Helper()
	m, s, _, chat := setup(t)
	e := &replyEngine{reply: reply}
	m.engine = e
	return m, s, e, chat
}

func TestExplicitMemoryIsSavedAndSaid(t *testing.T) {
	m, s, e, chat := memorySetup(t, func(engine.ChatRequest) string { return "Tamam." })
	run := waitStatus(t, s, send(t, m, chat, "Bunu hatırla: kısa cevap severim").RunID, store.StatusComplete)
	if !strings.Contains(run.Content, "Hafızaya kaydettim: kısa cevap severim") {
		t.Fatalf("%q", run.Content)
	}
	list, _ := s.ListMemories(ctx, store.LocalUserID)
	if len(list) != 1 || list[0].Suggested {
		t.Fatalf("%+v", list)
	}
	other, _ := s.CreateChat(ctx, store.LocalUserID, "m")
	waitStatus(t, s, send(t, m, other.ID, "selam").RunID, store.StatusComplete)
	if got := e.asked[len(e.asked)-1].Messages[0].Content; !strings.Contains(got, "kısa cevap severim") {
		t.Fatalf("%q", got)
	}
}

func TestMemoryOffChatSavesNothing(t *testing.T) {
	m, s, _, _ := memorySetup(t, func(engine.ChatRequest) string { return "Ankara'da yaşıyor" })
	c, _ := s.CreateChatWith(ctx, store.LocalUserID, store.NewChat{Model: "m", MemoryOff: true})
	run := waitStatus(t, s, send(t, m, c.ID, "Bunu hatırla: ben Ankara'da yaşıyorum").RunID, store.StatusComplete)
	m.wg.Wait()
	list, _ := s.ListMemories(ctx, store.LocalUserID)
	if len(list) != 0 || !strings.Contains(run.Content, "hafızasız") {
		t.Fatalf("%+v %q", list, run.Content)
	}
}

func TestSuggestionWaitsForApproval(t *testing.T) {
	m, s, e, chat := memorySetup(t, func(r engine.ChatRequest) string {
		if r.Messages[0].Content == suggestPrompt {
			return "Kullanıcı Ankara'da yaşıyor."
		}
		return "Güzel şehir."
	})
	waitStatus(t, s, send(t, m, chat, "Ben Ankara'da yaşıyorum, hava nasıl olur?").RunID, store.StatusComplete)
	m.wg.Wait()
	list, _ := s.ListMemories(ctx, store.LocalUserID)
	if len(list) != 1 || !list[0].Suggested || list[0].Text != "Kullanıcı Ankara'da yaşıyor." {
		t.Fatalf("%+v", list)
	}
	// Kişisel bir şey yoksa modele hiç sorulmaz; ayar kapalıyken de.
	n := len(e.asked)
	waitStatus(t, s, send(t, m, chat, "Işık neden kırılır?").RunID, store.StatusComplete)
	_ = s.SetSetting(ctx, store.SuggestionsOffKey, "1")
	time.Sleep(10 * time.Millisecond)
	waitStatus(t, s, send(t, m, chat, "Ben İzmir'i severim").RunID, store.StatusComplete)
	m.wg.Wait()
	if len(e.asked) != n+2 {
		t.Fatalf("%d fazladan istek", len(e.asked)-n-2)
	}
}
