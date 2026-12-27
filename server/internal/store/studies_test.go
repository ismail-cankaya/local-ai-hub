package store

import (
	"errors"
	"testing"
	"time"
)

func TestStudyReviewsAndKeepsItsNote(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	f, err := s.AddFile(ctx, LocalUserID, "not.md", 1, []FilePart{{"satır 1", "Su yüz derecede kaynar."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddStudy(ctx, "baska", f.ID, "cards", "m", 5); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	x, err := s.AddStudy(ctx, LocalUserID, f.ID, "questions", "m", 5)
	if err != nil {
		t.Fatal(err)
	}
	items := []StudyItem{{Question: "Su kaç derecede kaynar?", Answer: "yüz", Options: []string{"on", "yüz"}, Label: "satır 1", Quote: "Su yüz derecede kaynar."}, {Question: "b", Answer: "c", Quote: "d"}}
	if err := errors.Join(s.SetStudyItems(ctx, x.ID, items, 3), s.FinishStudy(ctx, x.ID, StatusComplete, "")); err != nil {
		t.Fatal(err)
	}
	if x, _ = s.GetStudy(ctx, LocalUserID, x.ID); x.Count != 2 || x.Due != 2 || x.Dropped != 3 || x.FileName != "not.md" {
		t.Fatal(x)
	}
	due := func() time.Duration {
		list, err := s.StudyItems(ctx, x.ID)
		if err != nil || len(list) != 2 || len(list[0].Options) != 2 {
			t.Fatal(list, err)
		}
		return time.Until(time.UnixMilli(list[0].DueAt)).Round(time.Hour)
	}
	for _, step := range []struct {
		known bool
		days  int
	}{{true, 1}, {true, 3}, {true, 7}, {false, 0}, {true, 1}} {
		if err := s.ReviewStudy(ctx, LocalUserID, x.ID, 1, step.known); err != nil {
			t.Fatal(err)
		}
		if got := due(); got != time.Duration(step.days)*24*time.Hour {
			t.Fatal(step, got)
		}
	}
	if err := s.ReviewStudy(ctx, "baska", x.ID, 1, true); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}

	// Set durdukça not silinmez, set silinince o da gider.
	if err := s.PruneUploads(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReadFile(ctx, LocalUserID, f.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteStudy(ctx, LocalUserID, x.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReadFile(ctx, LocalUserID, f.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
