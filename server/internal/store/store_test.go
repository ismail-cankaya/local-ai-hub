package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenIsRepeatableAndKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt", "hub.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.SchemaVersion(context.Background())
	if err != nil || first < 1 {
		t.Fatalf("sürüm=%d hata=%v", first, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatalf("ikinci açılış: %v", err)
	}
	defer s.Close()
	second, _ := s.SchemaVersion(context.Background())
	if second != first {
		t.Fatalf("sürüm değişti: %d -> %d", first, second)
	}
	var name string
	if err := s.db.QueryRow(`SELECT name FROM users WHERE id = ?`, LocalUserID).Scan(&name); err != nil {
		t.Fatalf("yerel kullanıcı yok: %v", err)
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var on int
	if err := s.db.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil || on != 1 {
		t.Fatalf("foreign_keys=%d hata=%v", on, err)
	}
}
