package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupAndRestoreBringChatsBack(t *testing.T) {
	s, path := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	turn := must(s.StartTurn(ctx, LocalUserID, c.ID, "eski soru", "m"))
	if err := s.FinishRun(ctx, turn.RunID, RunResult{Status: StatusComplete, Content: "eski cevap"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDevice(ctx, LocalUserID, "telefon", "ozet"); err != nil {
		t.Fatal(err)
	}
	b := must(s.Backup(ctx, BackupManual))
	later := must(s.CreateChat(ctx, LocalUserID, "m"))
	must(s.StartTurn(ctx, LocalUserID, later.ID, "yeni soru", "m"))

	if err := s.PrepareRestore(ctx, b.Name); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = must(Open(path))
	defer s.Close()
	chats := must(s.ListChats(ctx, LocalUserID))
	if len(chats) != 1 || chats[0].ID != c.ID {
		t.Fatalf("%+v", chats)
	}
	if d := must(s.ListDevices(ctx, LocalUserID)); len(d) != 0 {
		t.Fatalf("eski cihaz geri geldi: %+v", d)
	}
	kinds := ""
	for _, b := range must(s.Backups()) {
		kinds += b.Kind + " "
	}
	if !strings.Contains(kinds, BackupRestore) {
		t.Fatalf("geri yüklemeden önceki veri saklanmadı: %s", kinds)
	}
	// İkinci açılış aynı yedeği yeniden yüklemez.
	must(s.CreateChat(ctx, LocalUserID, "m"))
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "restore.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("bekleyen dosya duruyor")
	}
}

func TestRestoreRefusesBadFiles(t *testing.T) {
	s, _ := open(t)
	b := must(s.Backup(ctx, BackupManual))
	if err := os.WriteFile(filepath.Join(s.BackupDir(), b.Name), []byte("bozuk dosya bozuk dosya"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.PrepareRestore(ctx, b.Name); !errors.Is(err, ErrBadBackup) {
		t.Fatalf("bozuk yedek: %v", err)
	}
	for _, name := range []string{"", "yok.db", `..\hub.db`, "../hub.db"} {
		if err := s.PrepareRestore(ctx, name); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestDailyBackupRunsOncePerDayAndPrunesOnlyItsOwn(t *testing.T) {
	s, _ := open(t)
	must(s.Backup(ctx, BackupManual))
	day := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	for i := range 20 {
		at := day.AddDate(0, 0, i)
		for _, hour := range []time.Duration{0, time.Hour} {
			if err := s.DailyBackup(ctx, at.Add(hour)); err != nil {
				t.Fatal(err)
			}
		}
	}
	auto, manual := 0, 0
	for _, b := range must(s.Backups()) {
		switch b.Kind {
		case BackupAuto:
			auto++
		case BackupManual:
			manual++
		}
	}
	if auto != 14 || manual != 1 {
		t.Fatalf("kendiliğinden=%d elle=%d", auto, manual)
	}
}

func TestSchemaChangeKeepsACopyFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	old := must(connect(path))
	if err := old.migrate(ctx, migrationFiles()[:4]); err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.Exec(`INSERT INTO chats VALUES ('c', 'local', 'IŞIK', 'm', 'q', 1, 1);
		INSERT INTO messages VALUES ('q', 'local', 'c', NULL, 'user', 'eski prizma sorusu', 1)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	s := must(Open(path))
	defer s.Close()
	for _, q := range []string{"prizma", "ışık"} {
		if got := must(s.Search(ctx, LocalUserID, q)); len(got) != 1 {
			t.Errorf("güncellemeden önceki sohbet %q ile bulunamadı", q)
		}
	}
	if l := must(s.Backups()); len(l) != 1 || l[0].Kind != BackupSchema {
		t.Fatalf("%+v", l)
	}
}
