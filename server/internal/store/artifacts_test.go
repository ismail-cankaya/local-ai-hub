package store

import (
	"errors"
	"testing"
)

func TestArtifactVersions(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	a := must(s.AddArtifact(ctx, LocalUserID, c.ID, "Rapor", "markdown", "bir"))
	if again := must(s.AddArtifact(ctx, LocalUserID, c.ID, "Rapor", "markdown", "bir")); again.ID != a.ID {
		t.Fatal("aynı içerik ikinci kez açıldı")
	}
	if n := must(s.AddVersion(ctx, LocalUserID, a.ID, 1, "iki", "kısalt")); n != 2 {
		t.Fatalf("%d", n)
	}
	if _, err := s.AddVersion(ctx, LocalUserID, a.ID, 1, "üç", ""); !errors.Is(err, ErrStale) {
		t.Fatalf("eski sürümün üstüne yazıldı: %v", err)
	}
	if v := must(s.GetVersion(ctx, LocalUserID, a.ID, 1)); v.Content != "bir" {
		t.Fatalf("%+v", v)
	}
	got, versions, err := s.GetArtifact(ctx, LocalUserID, a.ID)
	if err != nil || got.Version != 2 || got.Content != "iki" || len(versions) != 2 || versions[0].N != 2 || versions[0].Note != "kısalt" {
		t.Fatalf("%+v %+v %v", got, versions, err)
	}
	if list := must(s.ListArtifacts(ctx, LocalUserID, c.ID)); len(list) != 1 || list[0].Title != "Rapor" {
		t.Fatalf("%+v", list)
	}
	if _, err := s.AddArtifact(ctx, "başkası", c.ID, "x", "markdown", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("başka kullanıcı ekledi: %v", err)
	}
	if err := s.DeleteArtifact(ctx, LocalUserID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetArtifact(ctx, LocalUserID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
