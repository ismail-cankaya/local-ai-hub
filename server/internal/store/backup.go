package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Yedek türleri dosya adının başında durur (ADR-0012).
const (
	BackupAuto    = "gunluk"
	BackupManual  = "elle"
	BackupSchema  = "guncelleme-oncesi"
	BackupRestore = "geri-yukleme-oncesi"

	keepAuto    = 14
	stampLayout = "20060102-150405.000"
	pendingName = "restore.db"
)

var (
	ErrBadBackup = errors.New("yedek dosyası kullanılamıyor")
	backupName   = regexp.MustCompile(`^(gunluk|elle|guncelleme-oncesi|geri-yukleme-oncesi)-(\d{8}-\d{6}\.\d{3})\.db$`)
)

type Backup struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	SizeBytes int64  `json:"sizeBytes"`
	CreatedAt int64  `json:"createdAt"`
}

func (s *Store) BackupDir() string { return filepath.Join(filepath.Dir(s.path), "backups") }

func (s *Store) Backup(ctx context.Context, kind string) (Backup, error) {
	return s.backupAt(ctx, kind, time.Now())
}

func (s *Store) backupAt(ctx context.Context, kind string, at time.Time) (Backup, error) {
	if err := os.MkdirAll(s.BackupDir(), 0o700); err != nil {
		return Backup{}, err
	}
	name := kind + "-" + at.Format(stampLayout) + ".db"
	target := filepath.Join(s.BackupDir(), name)
	// Yarım kalan dosya yedek sayılmasın diye ad en son verilir.
	partial := target + ".tmp"
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, partial); err != nil {
		os.Remove(partial)
		return Backup{}, err
	}
	if err := os.Rename(partial, target); err != nil {
		return Backup{}, err
	}
	return readBackup(target)
}

func readBackup(path string) (Backup, error) {
	name := filepath.Base(path)
	m := backupName.FindStringSubmatch(name)
	if m == nil {
		return Backup{}, ErrNotFound
	}
	at, err := time.ParseInLocation(stampLayout, m[2], time.Local)
	if err != nil {
		return Backup{}, ErrNotFound
	}
	info, err := os.Stat(path)
	if err != nil {
		return Backup{}, err
	}
	return Backup{Name: name, Kind: m[1], SizeBytes: info.Size(), CreatedAt: at.UnixMilli()}, nil
}

// Backups yedekleri yeniden eskiye sıralar.
func (s *Store) Backups() ([]Backup, error) {
	files, err := filepath.Glob(filepath.Join(s.BackupDir(), "*.db"))
	if err != nil {
		return nil, err
	}
	out := []Backup{}
	for _, f := range files {
		if b, err := readBackup(f); err == nil {
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(a, b Backup) int { return int(b.CreatedAt - a.CreatedAt) })
	return out, nil
}

// DailyBackup o gün yedek alınmadıysa alır ve kendi eskilerini ayıklar.
func (s *Store) DailyBackup(ctx context.Context, at time.Time) error {
	list, err := s.Backups()
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(list, func(b Backup) bool { return b.Kind != BackupAuto })
	if len(list) > 0 && time.UnixMilli(list[0].CreatedAt).Format(time.DateOnly) == at.Format(time.DateOnly) {
		return nil
	}
	if _, err := s.backupAt(ctx, BackupAuto, at); err != nil {
		return err
	}
	for i, b := range list {
		if i >= keepAuto-1 {
			if err := os.Remove(filepath.Join(s.BackupDir(), b.Name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// PrepareRestore yedeği denetler ve sonraki açılış için hazırlar; çalışan veriye dokunmaz.
func (s *Store) PrepareRestore(ctx context.Context, name string) error {
	if !backupName.MatchString(name) {
		return ErrNotFound
	}
	pending := filepath.Join(filepath.Dir(s.path), pendingName)
	partial := pending + ".tmp"
	if err := copyFile(filepath.Join(s.BackupDir(), name), partial); errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := cleanForRestore(ctx, partial); err != nil {
		os.Remove(partial)
		return fmt.Errorf("%w: %w", ErrBadBackup, err)
	}
	return os.Rename(partial, pending)
}

// cleanForRestore kopyayı denetler ve cihazları siler; iptal edilmiş bir telefon yedekle geri gelmesin.
func cleanForRestore(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var state string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&state); err != nil {
		return err
	}
	var schema, devices int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT user_version FROM pragma_user_version), (SELECT count(*) FROM sqlite_schema WHERE name = 'devices')`).Scan(&schema, &devices); err != nil {
		return err
	}
	if state != "ok" || schema < 1 || schema > len(migrationFiles()) {
		return fmt.Errorf("denetim=%s şema=%d", state, schema)
	}
	if devices > 0 {
		if _, err := db.ExecContext(ctx, `DELETE FROM devices`); err != nil {
			return err
		}
	}
	if schema >= 25 { // geri alınmış paylaşım yedekle birlikte açılmasın
		_, err = db.ExecContext(ctx, `DELETE FROM shares`)
	}
	return err
}

// applyRestore bekleyen yedeği veritabanı açılmadan yerine koyar.
func applyRestore(path string) error {
	pending := filepath.Join(filepath.Dir(path), pendingName)
	if _, err := os.Stat(pending); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, err := os.Stat(path); err == nil {
		old, err := connect(path)
		if err != nil {
			return err
		}
		_, err = old.Backup(context.Background(), BackupRestore)
		if err := errors.Join(err, old.Close()); err != nil {
			return fmt.Errorf("geri yüklemeden önce yedek alınamadı: %w", err)
		}
	}
	return replaceDatabase(pending, path)
}

// UndoUpgrade denenip geri alınan bir sürüm şemayı ilerlettiyse, onun şema değişikliğinden önce aldığı yedeği yerine koyar.
// İlerlemiş veritabanı da yedek olarak saklanır. Şema bu programın tanıdığı gibiyse hiçbir şey yapmaz.
func UndoUpgrade(ctx context.Context, path string, since time.Time) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	s, err := connect(path)
	if err != nil {
		return err
	}
	defer s.Close()
	schema, err := s.SchemaVersion(ctx)
	if err != nil || schema <= len(migrationFiles()) {
		return err
	}
	list, err := s.Backups()
	if err != nil {
		return err
	}
	// En eskisi: denemenin ilk açılışında, veri değişmeden alınan.
	i := -1
	for n, b := range list {
		if b.Kind == BackupSchema && b.CreatedAt >= since.UnixMilli() {
			i = n
		}
	}
	if i < 0 {
		return errors.New("geri dönülecek yedek bulunamadı")
	}
	partial := path + ".undo"
	if err := copyFile(filepath.Join(s.BackupDir(), list[i].Name), partial); err != nil {
		return err
	}
	if _, err := s.Backup(ctx, BackupRestore); err != nil {
		return err
	}
	if err := s.Close(); err != nil {
		return err
	}
	return replaceDatabase(partial, path)
}

func replaceDatabase(from, path string) error {
	// Eski günlük dosyaları yeni veritabanına uygulanmamalı.
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(from, path)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

func migrationFiles() []string {
	entries, _ := migrations.ReadDir("migrations") // gömülü klasör, hata vermez; ada göre sıralı
	out := []string{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			out = append(out, "migrations/"+e.Name())
		}
	}
	return out
}
