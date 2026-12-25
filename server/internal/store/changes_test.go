package store

import (
	"testing"
	"time"
)

func TestChangesAreOrderedAndCollapsedPerChat(t *testing.T) {
	s, _ := open(t)
	a := must(s.CreateChat(ctx, LocalUserID, "m"))
	b := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, a.ID, "1", "m"))
	must(s.StartTurn(ctx, LocalUserID, b.ID, "2", "m"))
	seen := must(s.ChangesAfter(ctx, LocalUserID, 0))
	if len(seen) != 2 || seen[0].ID != a.ID || seen[1].ID != b.ID {
		t.Fatalf("%+v", seen)
	}
	last := seen[1].Seq
	if err := s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete}); err != nil {
		t.Fatal(err)
	}
	next := must(s.ChangesAfter(ctx, LocalUserID, last))
	if len(next) != 1 || next[0].ID != a.ID || next[0].Seq <= last {
		t.Fatalf("%+v", next)
	}
	if all := must(s.ChangesAfter(ctx, LocalUserID, 0)); len(all) != 2 {
		t.Fatalf("tablo büyüyor: %+v", all)
	}
	if other := must(s.ChangesAfter(ctx, "baska", 0)); len(other) != 0 {
		t.Fatalf("başka kullanıcı gördü: %+v", other)
	}
}

func TestWatchWakesOnChange(t *testing.T) {
	s, _ := open(t)
	wake, stop := s.Watch()
	defer stop()
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	must(s.StartTurn(ctx, LocalUserID, c.ID, "1", "m"))
	select {
	case <-wake:
	case <-time.After(time.Second):
		t.Fatal("değişiklik bildirilmedi")
	}
}
