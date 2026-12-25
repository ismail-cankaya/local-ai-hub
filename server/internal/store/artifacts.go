package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

// ErrStale değişikliğin eski bir sürüme dayandığını söyler.
var ErrStale = errors.New("çalışma bu arada değişti")

type Artifact struct {
	ID       string `json:"id"`
	ChatID   string `json:"chatId"`
	Title    string `json:"title"`
	Language string `json:"language"`
	Version  int    `json:"version"`
	Content  string `json:"content,omitempty"`
}

type Version struct {
	N         int    `json:"n"`
	Note      string `json:"note"`
	CreatedAt int64  `json:"createdAt"`
	Content   string `json:"content,omitempty"`
}

// AddArtifact sohbette yeni bir çalışma açar; aynı metinle açılmış olan varsa onu döner.
func (s *Store) AddArtifact(ctx context.Context, userID, chatID, title, language, content string) (Artifact, error) {
	a := Artifact{ID: rand.Text(), ChatID: chatID, Title: makeTitle(title), Language: language, Version: 1}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := getChat(ctx, tx, userID, chatID); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `SELECT a.id, a.title, (SELECT max(n) FROM artifact_versions WHERE artifact_id = a.id)
			FROM artifacts a JOIN artifact_versions v ON v.artifact_id = a.id AND v.n = 1
			WHERE a.chat_id = ? AND a.language = ? AND v.content = ? LIMIT 1`, chatID, language, content).Scan(&a.ID, &a.Title, &a.Version)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		t := now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO artifacts (id, user_id, chat_id, title, language, created_at) VALUES (?, ?, ?, ?, ?, ?)`, a.ID, userID, chatID, a.Title, language, t); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO artifact_versions (artifact_id, n, content, note, created_at) VALUES (?, 1, ?, '', ?)`, a.ID, content, t)
		return err
	})
	return a, err
}

// AddVersion base hâlâ son sürümse yenisini ekler ve numarasını döner.
func (s *Store) AddVersion(ctx context.Context, userID, id string, base int, content, note string) (n int, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(v.n), 0) FROM artifacts a JOIN artifact_versions v ON v.artifact_id = a.id WHERE a.id = ? AND a.user_id = ?`, id, userID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if n != base {
			return ErrStale
		}
		n++
		_, err := tx.ExecContext(ctx, `INSERT INTO artifact_versions (artifact_id, n, content, note, created_at) VALUES (?, ?, ?, ?, ?)`, id, n, content, note, now())
		return err
	})
	return n, err
}

func (s *Store) GetVersion(ctx context.Context, userID, id string, n int) (v Version, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT v.n, v.note, v.created_at, v.content FROM artifact_versions v JOIN artifacts a ON a.id = v.artifact_id
		WHERE a.id = ? AND a.user_id = ? AND v.n = ?`, id, userID, n).Scan(&v.N, &v.Note, &v.CreatedAt, &v.Content)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return v, err
}

const artifactQuery = `SELECT a.id, a.chat_id, a.title, a.language, v.n, v.content FROM artifacts a
	JOIN artifact_versions v ON v.artifact_id = a.id AND v.n = (SELECT max(n) FROM artifact_versions WHERE artifact_id = a.id) WHERE a.user_id = ? AND `

// GetArtifact son sürümün metnini ve sürüm listesini, en yenisi başta verir.
func (s *Store) GetArtifact(ctx context.Context, userID, id string) (a Artifact, versions []Version, err error) {
	err = s.db.QueryRowContext(ctx, artifactQuery+`a.id = ?`, userID, id).Scan(&a.ID, &a.ChatID, &a.Title, &a.Language, &a.Version, &a.Content)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return a, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT n, note, created_at FROM artifact_versions WHERE artifact_id = ? ORDER BY n DESC`, id)
	if err != nil {
		return a, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Version
		if err := rows.Scan(&v.N, &v.Note, &v.CreatedAt); err != nil {
			return a, nil, err
		}
		versions = append(versions, v)
	}
	return a, versions, rows.Err()
}

// ListArtifacts sohbetin çalışmalarını metinleri olmadan verir.
func (s *Store) ListArtifacts(ctx context.Context, userID, chatID string) ([]Artifact, error) {
	rows, err := s.db.QueryContext(ctx, artifactQuery+`a.chat_id = ? ORDER BY a.created_at, a.rowid`, userID, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Artifact{}
	for rows.Next() {
		var a Artifact
		if err := rows.Scan(&a.ID, &a.ChatID, &a.Title, &a.Language, &a.Version, &a.Content); err != nil {
			return nil, err
		}
		a.Content = ""
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) DeleteArtifact(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM artifacts WHERE id = ? AND user_id = ?`, id, userID))
}
