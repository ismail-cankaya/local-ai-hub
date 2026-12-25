// Package store bütün kalıcı veriyi tek SQLite dosyasında tutar.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// LocalUserID, giriş gelene kadar (1.2) bütün kayıtların sahibidir.
const LocalUserID = "local"

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db       *sql.DB
	path     string
	watchers watchers
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := applyRestore(path); err != nil {
		return nil, err
	}
	s, err := connect(path)
	if err != nil {
		return nil, err
	}
	if err := s.migrate(context.Background(), migrationFiles()); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func connect(path string) (*Store, error) {
	q := url.Values{"_pragma": {"foreign_keys(1)", "journal_mode(WAL)", "synchronous(NORMAL)", "busy_timeout(5000)"}}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &Store{db: db, path: path}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) SchemaVersion(ctx context.Context) (v int, err error) {
	err = s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v)
	return v, err
}

// migrate dosyaları ad sırasıyla uygular; user_version uygulanan dosya sayısıdır.
func (s *Store) migrate(ctx context.Context, files []string) error {
	current, err := s.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	if current > len(files) {
		return fmt.Errorf("veritabanı bu programdan yeni (şema %d, bilinen %d)", current, len(files))
	}
	if current > 0 && current < len(files) {
		if _, err := s.Backup(ctx, BackupSchema); err != nil {
			return fmt.Errorf("güncellemeden önce yedek alınamadı: %w", err)
		}
	}
	for i := current; i < len(files); i++ {
		body, err := migrations.ReadFile(files[i])
		if err != nil {
			return err
		}
		err = s.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("%s: %w", files[i], err)
		}
	}
	return nil
}

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
