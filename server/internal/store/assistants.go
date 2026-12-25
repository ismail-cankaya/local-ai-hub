package store

import (
	"context"
	"crypto/rand"
	"strings"
)

// InstructionsKey bütün sohbetlerde geçerli genel talimatın ayar adıdır.
const InstructionsKey = "instructions"

type Assistant struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
	Model        string `json:"model"`
}

type Prompt struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// SaveAssistant kimliği boş olanı ekler, dolu olanı değiştirir.
func (s *Store) SaveAssistant(ctx context.Context, userID string, a Assistant) (Assistant, error) {
	if a.ID != "" {
		return a, oneRow(s.db.ExecContext(ctx, `UPDATE assistants SET name = ?, instructions = ?, model = ? WHERE id = ? AND user_id = ?`,
			a.Name, a.Instructions, a.Model, a.ID, userID))
	}
	a.ID = rand.Text()
	_, err := s.db.ExecContext(ctx, `INSERT INTO assistants (id, user_id, name, instructions, model, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		a.ID, userID, a.Name, a.Instructions, a.Model, now())
	return a, err
}

func (s *Store) DeleteAssistant(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM assistants WHERE id = ? AND user_id = ?`, id, userID))
}

func (s *Store) ListAssistants(ctx context.Context, userID string) ([]Assistant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, instructions, model FROM assistants WHERE user_id = ? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Assistant{}
	for rows.Next() {
		var a Assistant
		if err := rows.Scan(&a.ID, &a.Name, &a.Instructions, &a.Model); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Instructions sohbette geçerli talimatı verir: önce genel, sonra asistanın kendisininki.
func (s *Store) Instructions(ctx context.Context, userID, chatID string) (string, error) {
	general, err := s.Setting(ctx, InstructionsKey)
	if err != nil {
		return "", err
	}
	var own string
	err = s.db.QueryRowContext(ctx, `SELECT coalesce((SELECT a.instructions FROM chats c JOIN assistants a ON a.id = c.assistant_id
		WHERE c.id = ? AND c.user_id = ?), '')`, chatID, userID).Scan(&own)
	return strings.TrimSpace(general + "\n\n" + own), err
}

func (s *Store) SavePrompt(ctx context.Context, userID string, p Prompt) (Prompt, error) {
	if p.ID != "" {
		return p, oneRow(s.db.ExecContext(ctx, `UPDATE prompts SET title = ?, content = ? WHERE id = ? AND user_id = ?`, p.Title, p.Content, p.ID, userID))
	}
	p.ID = rand.Text()
	_, err := s.db.ExecContext(ctx, `INSERT INTO prompts (id, user_id, title, content, created_at) VALUES (?, ?, ?, ?, ?)`, p.ID, userID, p.Title, p.Content, now())
	return p, err
}

func (s *Store) DeletePrompt(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM prompts WHERE id = ? AND user_id = ?`, id, userID))
}

func (s *Store) ListPrompts(ctx context.Context, userID string) ([]Prompt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, content FROM prompts WHERE user_id = ? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Prompt{}
	for rows.Next() {
		var p Prompt
		if err := rows.Scan(&p.ID, &p.Title, &p.Content); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
