package store

import (
	"errors"
	"testing"
	"time"
)

func TestFilesTravelWithTheMessageAndItsEdit(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	f := must(s.AddFile(ctx, LocalUserID, "not \"1\".pdf", 99, []FilePart{{Label: "sayfa 1", Text: "bir"}, {Label: "sayfa 2", Text: "iki"}}, nil))
	turn := must(s.StartTurnWith(ctx, LocalUserID, c.ID, "soru", "m", Attachments{Files: []string{f.ID}}))
	_ = s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete, Content: "x"})
	path := must(s.ActivePath(ctx, LocalUserID, c.ID))
	if len(path[0].Files) != 1 || path[0].Files[0] != f || f.Parts != 2 || path[1].Files != nil {
		t.Fatalf("%+v", path)
	}
	edit := must(s.StartEdit(ctx, LocalUserID, c.ID, path[0].ID, "yeni", "m"))
	_ = s.FinishRun(ctx, edit.RunID, RunResult{Status: StatusComplete, Content: "x"})
	if got := must(s.ActivePath(ctx, LocalUserID, c.ID)); len(got[0].Files) != 1 {
		t.Fatalf("düzenlenen soruda dosya kayboldu: %+v", got[0])
	}
	got, parts, err := s.ReadFile(ctx, LocalUserID, f.ID)
	if err != nil || got != f || len(parts) != 2 || parts[1].Text != "iki" {
		t.Fatalf("%+v %+v %v", got, parts, err)
	}
	if _, _, err := s.ReadFile(ctx, "baska", f.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestFilesAreRemovedWithTheirChatOrWhenUnused(t *testing.T) {
	s, _ := open(t)
	count := func() (n int) {
		if err := s.db.QueryRow(`SELECT count(*) FROM file_parts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	part := []FilePart{{Label: "a", Text: "b"}}
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	f := must(s.AddFile(ctx, LocalUserID, "a", 1, part, nil))
	must(s.AddFile(ctx, LocalUserID, "kullanılmayan", 1, part, nil))
	turn := must(s.StartTurnWith(ctx, LocalUserID, c.ID, "soru", "m", Attachments{Files: []string{f.ID}}))
	_ = s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete})
	if err := s.PruneUploads(ctx, time.Now().Add(time.Hour)); err != nil || count() != 1 {
		t.Fatalf("%d %v", count(), err)
	}
	_ = s.TrashChat(ctx, LocalUserID, c.ID)
	if err := s.DeleteChat(ctx, LocalUserID, c.ID); err != nil || count() != 0 {
		t.Fatalf("%d %v", count(), err)
	}
}
