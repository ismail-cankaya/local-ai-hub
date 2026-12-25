package store

import (
	"errors"
	"strings"
	"testing"
)

func chatWith(t *testing.T, s *Store, question, answer string) string {
	t.Helper()
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, question, "m"))
	if err := s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete, Content: answer}); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func TestSearchFindsTurkishWordsInQuestionsAndAnswers(t *testing.T) {
	s, _ := open(t)
	light := chatWith(t, s, "IŞIK neden kırılır?", "Ortam değişince hız değişir.")
	books := chatWith(t, s, "Öneri ver", "Sana birkaç kitaplar listesi hazırladım, İstanbul üzerine.")
	for query, want := range map[string]string{
		"ışık": light, "isik": light, "Işık kırıl": light, "KİTAP": books, "istanbul": books, "ortam": light,
	} {
		got := must(s.Search(ctx, LocalUserID, query))
		if len(got) != 1 || got[0].Chat.ID != want {
			t.Errorf("%q: %+v", query, got)
		}
	}
	if got := must(s.Search(ctx, LocalUserID, "istanbul")); !strings.Contains(got[0].Excerpt, "İstanbul üzerine") {
		t.Errorf("alıntı özgün metinden değil: %q", got[0].Excerpt)
	}
	for _, q := range []string{"", "  ", `"`, `a" OR "b`, "yokböyle", "*", "NEAR("} {
		if got, err := s.Search(ctx, LocalUserID, q); err != nil || len(got) != 0 {
			t.Errorf("%q: %v %v", q, got, err)
		}
	}
	if got := must(s.Search(ctx, "baska", "ortam")); len(got) != 0 {
		t.Errorf("başka kullanıcı gördü: %v", got)
	}
}

func TestSearchFollowsTitleAndTrash(t *testing.T) {
	s, _ := open(t)
	id := chatWith(t, s, "soru", "cevap")
	title := "Fizik ödevi"
	if err := s.UpdateChat(ctx, LocalUserID, id, ChatPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Search(ctx, LocalUserID, "fizik")); len(got) != 1 {
		t.Fatalf("%v", got)
	}
	if err := s.TrashChat(ctx, LocalUserID, id); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Search(ctx, LocalUserID, "fizik")); len(got) != 0 {
		t.Fatalf("çöpteki bulundu: %v", got)
	}
}

func TestInterruptedAnswerIsSearchable(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "soru", "m"))
	_ = s.SaveProgress(ctx, turn.RunID, "yarım kalan zürafa")
	_ = s.InterruptRunning(ctx)
	if got := must(s.Search(ctx, LocalUserID, "zürafa")); len(got) != 1 {
		t.Fatalf("%v", got)
	}
}

func TestPinFolderAndTags(t *testing.T) {
	s, _ := open(t)
	old := chatWith(t, s, "eski", "x")
	chatWith(t, s, "yeni", "x")
	folder := must(s.AddFolder(ctx, LocalUserID, "Okul"))
	yes, tags := true, []string{"fizik", " ödev ", "fizik", ""}
	if err := s.UpdateChat(ctx, LocalUserID, old, ChatPatch{Pinned: &yes, FolderID: &folder.ID, Tags: &tags}); err != nil {
		t.Fatal(err)
	}
	list := must(s.ListChats(ctx, LocalUserID))
	if list[0].ID != old || !list[0].Pinned || list[0].FolderID != folder.ID || strings.Join(list[0].Tags, ",") != "fizik,ödev" {
		t.Fatalf("%+v", list[0])
	}
	missing := "yok"
	if err := s.UpdateChat(ctx, LocalUserID, old, ChatPatch{FolderID: &missing}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("olmayan klasör: %v", err)
	}
	// Klasör silinince sohbet kalır.
	if err := s.DeleteFolder(ctx, LocalUserID, folder.ID); err != nil {
		t.Fatal(err)
	}
	if list := must(s.ListChats(ctx, LocalUserID)); len(list) != 2 || list[0].FolderID != "" {
		t.Fatalf("%+v", list)
	}
}

func TestTrashRestoreAndPermanentDelete(t *testing.T) {
	s, _ := open(t)
	id := chatWith(t, s, "soru", "cevap")
	tags := []string{"a"}
	_ = s.UpdateChat(ctx, LocalUserID, id, ChatPatch{Tags: &tags})
	if err := s.DeleteChat(ctx, LocalUserID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("çöpe atılmadan silindi: %v", err)
	}
	if err := s.TrashChat(ctx, LocalUserID, id); err != nil {
		t.Fatal(err)
	}
	if len(must(s.ListChats(ctx, LocalUserID))) != 0 || len(must(s.ListTrash(ctx, LocalUserID))) != 1 {
		t.Fatal("çöp kutusuna taşınmadı")
	}
	if _, err := s.StartTurn(ctx, LocalUserID, id, "x", "m"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("çöpteki sohbete yazıldı: %v", err)
	}
	if err := s.RestoreChat(ctx, LocalUserID, id); err != nil || len(must(s.ListChats(ctx, LocalUserID))) != 1 {
		t.Fatal("geri alınamadı")
	}
	_ = s.TrashChat(ctx, LocalUserID, id)
	if err := s.DeleteChat(ctx, "baska", id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("başka kullanıcı sildi: %v", err)
	}
	if err := s.DeleteChat(ctx, LocalUserID, id); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"chats", "messages", "runs", "chat_tags", "search"} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d kayıt kaldı (%v)", table, n, err)
		}
	}
}

func TestRunningChatCannotBeTrashed(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	must(s.StartTurn(ctx, LocalUserID, c.ID, "x", "m"))
	if err := s.TrashChat(ctx, LocalUserID, c.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("%v", err)
	}
}
