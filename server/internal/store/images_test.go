package store

import (
	"errors"
	"testing"
	"time"
)

func TestImagesTravelWithTheMessageAndItsEdit(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	a := must(s.AddImage(ctx, LocalUserID, "image/png", 10, 20, []byte("a")))
	b := must(s.AddImage(ctx, LocalUserID, "image/jpeg", 30, 40, []byte("b")))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "soru", "m", b.ID, a.ID))
	_ = s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete, Content: "x"})
	path := must(s.ActivePath(ctx, LocalUserID, c.ID))
	if len(path[0].Images) != 2 || path[0].Images[0] != b || path[0].Images[1] != a || len(path[1].Images) != 0 {
		t.Fatalf("%+v", path)
	}
	edit := must(s.StartEdit(ctx, LocalUserID, c.ID, path[0].ID, "yeni", "m"))
	_ = s.FinishRun(ctx, edit.RunID, RunResult{Status: StatusComplete, Content: "x"})
	if got := must(s.ActivePath(ctx, LocalUserID, c.ID)); len(got[0].Images) != 2 {
		t.Fatalf("düzenlenen soruda görsel kayboldu: %+v", got[0])
	}
	mime, data, err := s.ReadImage(ctx, LocalUserID, a.ID)
	if err != nil || mime != "image/png" || string(data) != "a" {
		t.Fatalf("%s %s %v", mime, data, err)
	}
	if _, _, err := s.ReadImage(ctx, "baska", a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestUnknownImageStopsTheMessage(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	if _, err := s.StartTurn(ctx, LocalUserID, c.ID, "soru", "m", "yok"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if len(must(s.ActivePath(ctx, LocalUserID, c.ID))) != 0 {
		t.Fatal("yarım mesaj kaldı")
	}
}

func TestImagesAreRemovedWithTheirChatOrWhenUnused(t *testing.T) {
	s, _ := open(t)
	count := func() (n int) {
		if err := s.db.QueryRow(`SELECT count(*) FROM images`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	img := must(s.AddImage(ctx, LocalUserID, "image/png", 1, 1, []byte("a")))
	must(s.AddImage(ctx, LocalUserID, "image/png", 1, 1, []byte("kullanılmayan")))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "soru", "m", img.ID))
	_ = s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete})
	if err := s.PruneImages(ctx, time.Now().Add(-time.Hour)); err != nil || count() != 2 {
		t.Fatalf("yeni görsel silindi: %d %v", count(), err)
	}
	if err := s.PruneImages(ctx, time.Now().Add(time.Hour)); err != nil || count() != 1 {
		t.Fatalf("kullanılmayan kaldı: %d %v", count(), err)
	}
	// Belgede geçen görsel durur, belge silinince gider.
	used := must(s.AddImage(ctx, LocalUserID, "image/png", 1, 1, []byte("belgede")))
	a := must(s.AddArtifact(ctx, LocalUserID, c.ID, "b", "markdown", "![x](/api/v1/images/"+used.ID+")"))
	if err := s.PruneImages(ctx, time.Now().Add(time.Hour)); err != nil || count() != 2 {
		t.Fatalf("belgedeki görsel silindi: %d %v", count(), err)
	}
	_ = s.DeleteArtifact(ctx, LocalUserID, a.ID)
	if err := s.PruneImages(ctx, time.Now().Add(time.Hour)); err != nil || count() != 1 {
		t.Fatalf("belgesi silinen görsel kaldı: %d %v", count(), err)
	}
	_ = s.TrashChat(ctx, LocalUserID, c.ID)
	if err := s.DeleteChat(ctx, LocalUserID, c.ID); err != nil || count() != 0 {
		t.Fatalf("%d %v", count(), err)
	}
}
