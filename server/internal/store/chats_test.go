package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

var ctx = context.Background()

func open(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hub.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func contents(ms []Message) (out []string) {
	for _, m := range ms {
		out = append(out, m.Role+":"+m.Content)
	}
	return out
}

func TestTurnSurvivesReopen(t *testing.T) {
	s, path := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m1"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "Merhaba dünya", "m1"))
	if err := s.FinishRun(ctx, turn.RunID, RunResult{Content: "Selam", Status: StatusComplete}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = must(Open(path))
	defer s.Close()
	list := must(s.ListChats(ctx, LocalUserID))
	if len(list) != 1 || list[0].Title != "Merhaba dünya" {
		t.Fatalf("liste: %+v", list)
	}
	got := contents(must(s.ActivePath(ctx, LocalUserID, c.ID)))
	if len(got) != 2 || got[0] != "user:Merhaba dünya" || got[1] != "assistant:Selam" {
		t.Fatalf("yol: %v", got)
	}
}

func TestOneRunPerChat(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "a", "m"))
	if _, err := s.StartTurn(ctx, LocalUserID, c.ID, "b", "m"); !errors.Is(err, ErrBusy) {
		t.Fatalf("ikinci mesaj: %v", err)
	}
	if _, err := s.StartRegenerate(ctx, LocalUserID, c.ID, turn.Assistant.ID, "m"); !errors.Is(err, ErrBusy) {
		t.Fatalf("yeniden üretme: %v", err)
	}
}

func TestRegenerateKeepsOldAnswerAsSibling(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	first := must(s.StartTurn(ctx, LocalUserID, c.ID, "soru", "m"))
	_ = s.FinishRun(ctx, first.RunID, RunResult{Content: "eski", Status: StatusComplete})
	second := must(s.StartRegenerate(ctx, LocalUserID, c.ID, first.Assistant.ID, "m2"))
	_ = s.FinishRun(ctx, second.RunID, RunResult{Content: "yeni", Status: StatusComplete})
	got := contents(must(s.ActivePath(ctx, LocalUserID, c.ID)))
	if len(got) != 2 || got[1] != "assistant:yeni" {
		t.Fatalf("yol: %v", got)
	}
	if second.Assistant.ParentID != first.Assistant.ParentID {
		t.Fatal("yeni cevap aynı soruya bağlı değil")
	}
	var n int
	_ = s.db.QueryRow(`SELECT count(*) FROM messages WHERE content = 'eski'`).Scan(&n)
	if n != 1 {
		t.Fatal("eski cevap silindi")
	}
	if _, err := s.StartRegenerate(ctx, LocalUserID, c.ID, first.Assistant.ParentID, "m"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("kullanıcı mesajı yeniden üretildi: %v", err)
	}
}

func TestInterruptKeepsPartialText(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "a", "m"))
	if err := s.SaveProgress(ctx, turn.RunID, "yarım"); err != nil {
		t.Fatal(err)
	}
	if err := s.InterruptRunning(ctx); err != nil {
		t.Fatal(err)
	}
	last := must(s.ActivePath(ctx, LocalUserID, c.ID))[1]
	if last.Content != "yarım" || last.Status != StatusInterrupted {
		t.Fatalf("mesaj: %+v", last)
	}
	if _, err := s.StartTurn(ctx, LocalUserID, c.ID, "devam", "m"); err != nil {
		t.Fatalf("yarım kalan üretim sohbeti kilitledi: %v", err)
	}
}

func TestOtherUsersCannotReadChat(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "gizli", "m"))
	if _, err := s.GetChat(ctx, "baska", c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("sohbet: %v", err)
	}
	if _, err := s.GetRun(ctx, "baska", turn.RunID); !errors.Is(err, ErrNotFound) {
		t.Errorf("çalışma: %v", err)
	}
	if _, err := s.StartTurn(ctx, "baska", c.ID, "x", "m"); !errors.Is(err, ErrNotFound) {
		t.Errorf("mesaj: %v", err)
	}
}

func TestTitleIsShortAndSingleLine(t *testing.T) {
	if got := makeTitle("  Birinci satır\nikinci  "); got != "Birinci satır" {
		t.Errorf("%q", got)
	}
	long := ""
	for range 100 {
		long += "ş"
	}
	if got := []rune(makeTitle(long)); len(got) != 60 || got[59] != '…' {
		t.Errorf("uzunluk %d", len(got))
	}
}
