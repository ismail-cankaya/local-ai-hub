package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestUndoUpgradeBringsTheOldDatabaseBack(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "hub.db")
	s := must(Open(path))
	must(s.CreateChat(ctx, LocalUserID, "m"))
	_ = s.Close()
	before := time.Now()
	if err := UndoUpgrade(ctx, path, before); err != nil { // şema aynı: veri durur
		t.Fatal(err)
	}
	s = must(Open(path))
	// Yeni sürümün yaptığı gibi: yedek al, şemayı ilerlet, veriyi boz.
	must(s.Backup(ctx, BackupSchema))
	time.Sleep(2 * time.Millisecond)
	if _, err := s.db.Exec(`PRAGMA user_version = 9999`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM chats`); err != nil {
		t.Fatal(err)
	}
	must(s.Backup(ctx, BackupSchema)) // ikinci denemenin yedeği yeni şemadadır
	_ = s.Close()
	if _, err := Open(path); err == nil {
		t.Fatal("eski program yeni şemayı açtı")
	}
	if err := UndoUpgrade(ctx, path, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("denemeden önceki yedek kullanıldı")
	}
	if err := UndoUpgrade(ctx, path, before); err != nil {
		t.Fatal(err)
	}
	s = must(Open(path))
	defer s.Close()
	var chats int
	if err := s.db.QueryRow(`SELECT count(*) FROM chats`).Scan(&chats); err != nil || chats != 1 {
		t.Fatal(chats, err)
	}
	kinds := map[string]int{}
	for _, b := range must(s.Backups()) {
		kinds[b.Kind]++
	}
	if kinds[BackupRestore] != 1 {
		t.Fatal("değişen veritabanı saklanmadı", kinds)
	}
}
