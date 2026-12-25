package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

// Workspace bir proje klasörünün kopyasında çalışılan sohbettir.
type Workspace struct {
	ID        string `json:"id"`
	UserID    string `json:"-"`
	ChatID    string `json:"chatId"`
	Title     string `json:"title"`
	Folder    string `json:"folder"`
	Setup     string `json:"setup"`
	Test      string `json:"test"`
	Skipped   int    `json:"skipped"`
	CreatedAt int64  `json:"createdAt"`
}

func (s *Store) AddWorkspace(ctx context.Context, w Workspace) (Workspace, error) {
	if w.ID == "" {
		w.ID = rand.Text()
	}
	w.CreatedAt = now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO workspaces (id, user_id, chat_id, folder, setup_command, test_command, skipped, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.UserID, w.ChatID, w.Folder, w.Setup, w.Test, w.Skipped, w.CreatedAt)
	return w, err
}

const workspaceQuery = `SELECT w.id, w.user_id, w.chat_id, c.title, w.folder, w.setup_command, w.test_command, w.skipped, w.created_at FROM workspaces w JOIN chats c ON c.id = w.chat_id WHERE `

func scanWorkspace(row interface{ Scan(...any) error }) (w Workspace, err error) {
	return w, row.Scan(&w.ID, &w.UserID, &w.ChatID, &w.Title, &w.Folder, &w.Setup, &w.Test, &w.Skipped, &w.CreatedAt)
}

// Workspaces çöpte olmayan sohbetlerin çalışma alanlarını yeniden eskiye verir.
func (s *Store) Workspaces(ctx context.Context, userID string) ([]Workspace, error) {
	rows, err := s.db.QueryContext(ctx, workspaceQuery+`w.user_id = ? AND c.deleted_at IS NULL ORDER BY w.created_at DESC, w.rowid DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Workspace{}
	for rows.Next() {
		w, err := scanWorkspace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) workspace(ctx context.Context, where string, args ...any) (Workspace, error) {
	w, err := scanWorkspace(s.db.QueryRowContext(ctx, workspaceQuery+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return w, err
}

func (s *Store) Workspace(ctx context.Context, userID, id string) (Workspace, error) {
	return s.workspace(ctx, `w.user_id = ? AND w.id = ?`, userID, id)
}

// ChatWorkspace sohbetin çalışma alanıdır; yoksa ErrNotFound.
func (s *Store) ChatWorkspace(ctx context.Context, userID, chatID string) (Workspace, error) {
	return s.workspace(ctx, `w.user_id = ? AND w.chat_id = ?`, userID, chatID)
}

func (s *Store) SetWorkspaceCommands(ctx context.Context, userID, id, setup, test string) error {
	return oneRow(s.db.ExecContext(ctx, `UPDATE workspaces SET setup_command = ?, test_command = ? WHERE id = ? AND user_id = ?`, setup, test, id, userID))
}

// WorkspaceIDs çöptekiler dahil, dosyaları saklanması gereken bütün alanlardır.
func (s *Store) WorkspaceIDs(ctx context.Context) (out []string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		out, err = column(ctx, tx, `SELECT id FROM workspaces`)
		return err
	})
	return out, err
}
