package store

import (
	"errors"
	"testing"
)

func texts(l []Message) (out string) {
	for _, m := range l {
		out += m.Content + "|"
	}
	return out
}

func TestEditingOpensABranchAndBothStayReachable(t *testing.T) {
	s, _ := open(t)
	id := chatWith(t, s, "s1", "c1")
	turn := must(s.StartTurn(ctx, LocalUserID, id, "s2", "m"))
	_ = s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete, Content: "c2"})
	first := must(s.ActivePath(ctx, LocalUserID, id))

	edit := must(s.StartEdit(ctx, LocalUserID, id, first[0].ID, "s1 yeni", "m"))
	_ = s.FinishRun(ctx, edit.RunID, RunResult{Status: StatusComplete, Content: "c1 yeni"})
	now := must(s.ActivePath(ctx, LocalUserID, id))
	if texts(now) != "s1 yeni|c1 yeni|" {
		t.Fatalf("%s", texts(now))
	}
	if len(now[0].Siblings) != 2 || now[0].Siblings[0] != first[0].ID || len(now[1].Siblings) != 1 {
		t.Fatalf("%+v", now)
	}
	// Eski dala dönünce o dalın sonuna kadar gidilir.
	if err := s.SelectBranch(ctx, LocalUserID, id, first[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := texts(must(s.ActivePath(ctx, LocalUserID, id))); got != "s1|c1|s2|c2|" {
		t.Fatalf("%s", got)
	}
}

func TestRegeneratedAnswersAreSiblings(t *testing.T) {
	s, _ := open(t)
	id := chatWith(t, s, "s", "c1")
	path := must(s.ActivePath(ctx, LocalUserID, id))
	turn := must(s.StartRegenerate(ctx, LocalUserID, id, path[1].ID, "m"))
	if err := s.SelectBranch(ctx, LocalUserID, id, path[1].ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("cevap sürerken dal değişti: %v", err)
	}
	_ = s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete, Content: "c2"})
	if got := must(s.ActivePath(ctx, LocalUserID, id)); len(got[1].Siblings) != 2 {
		t.Fatalf("%+v", got[1])
	}
}

func TestBranchCallsCheckTheChat(t *testing.T) {
	s, _ := open(t)
	a, b := chatWith(t, s, "a", "x"), chatWith(t, s, "b", "x")
	other := must(s.ActivePath(ctx, LocalUserID, b))
	if err := s.SelectBranch(ctx, LocalUserID, a, other[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	for _, id := range []string{other[0].ID, must(s.ActivePath(ctx, LocalUserID, a))[1].ID} {
		if _, err := s.StartEdit(ctx, LocalUserID, a, id, "y", "m"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("başka sohbetin sorusu ya da bir cevap düzenlendi: %v", err)
		}
	}
}

func TestAssistantInstructionsFollowTheChat(t *testing.T) {
	s, _ := open(t)
	if err := s.SetSetting(ctx, InstructionsKey, "Kısa yaz."); err != nil {
		t.Fatal(err)
	}
	a := must(s.SaveAssistant(ctx, LocalUserID, Assistant{Name: "PHP öğretmeni", Instructions: "PHP anlat.", Model: "m"}))
	c := must(s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", AssistantID: a.ID}))
	if got := must(s.Instructions(ctx, LocalUserID, c.ID)); got != "Kısa yaz.\n\nPHP anlat." {
		t.Fatalf("%q", got)
	}
	a.Instructions = "PHP 8 anlat."
	must(s.SaveAssistant(ctx, LocalUserID, a))
	if got := must(s.Instructions(ctx, LocalUserID, c.ID)); got != "Kısa yaz.\n\nPHP 8 anlat." {
		t.Fatalf("değişiklik eski sohbete işlemedi: %q", got)
	}
	if _, err := s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", AssistantID: "yok"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := s.SaveAssistant(ctx, "baska", a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("başka kullanıcı değiştirdi: %v", err)
	}
	// Asistan silinince sohbet kalır, yalnızca genel talimat geçerli olur.
	if err := s.DeleteAssistant(ctx, LocalUserID, a.ID); err != nil {
		t.Fatal(err)
	}
	if got := must(s.Instructions(ctx, LocalUserID, c.ID)); got != "Kısa yaz." {
		t.Fatalf("%q", got)
	}
}

func TestPromptLibrary(t *testing.T) {
	s, _ := open(t)
	p := must(s.SavePrompt(ctx, LocalUserID, Prompt{Title: "Özetle", Content: "Şunu özetle:"}))
	p.Title = "Kısa özet"
	must(s.SavePrompt(ctx, LocalUserID, p))
	if l := must(s.ListPrompts(ctx, LocalUserID)); len(l) != 1 || l[0].Title != "Kısa özet" {
		t.Fatalf("%+v", l)
	}
	if err := s.DeletePrompt(ctx, LocalUserID, p.ID); err != nil || len(must(s.ListPrompts(ctx, LocalUserID))) != 0 {
		t.Fatal("silinmedi")
	}
}
