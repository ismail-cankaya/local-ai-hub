package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"strings"
	"unicode/utf8"
)

const (
	MaxMemory     = 200  // bir hatıranın en çok karakteri
	maxMemoryText = 1500 // isteme giren hatıraların toplam karakteri

	// SuggestionsOffKey doluysa asistan hatıra önermez.
	SuggestionsOffKey = "memory_suggestions_off"
)

type Memory struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Suggested bool   `json:"suggested"`
	CreatedAt int64  `json:"createdAt"`
}

// memoryChange hafıza değişikliğini öteki cihazlara da duyurur.
func (s *Store) memoryChange(ctx context.Context, userID, id string, fn func(*sql.Tx) error) error {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO changes (user_id, kind, entity_id) VALUES (?, 'memory', ?)`, userID, id)
		return err
	})
	if err == nil {
		s.notify()
	}
	return err
}

// AddMemory hatırayı ekler. Aynı metin varsa yenisi açılmaz; onaylı istek bekleyen öneriyi onaylar.
func (s *Store) AddMemory(ctx context.Context, userID, text string, suggested bool) (m Memory, err error) {
	err = s.memoryChange(ctx, userID, "", func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `INSERT INTO memories (id, user_id, text, suggested, created_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id, text) DO UPDATE SET suggested = min(suggested, excluded.suggested) RETURNING id, text, suggested, created_at`,
			rand.Text(), userID, cleanMemory(text), suggested, now()).Scan(&m.ID, &m.Text, &m.Suggested, &m.CreatedAt)
	})
	return m, err
}

// UpdateMemory metni değiştirir; öneriyse onaylamış olur.
func (s *Store) UpdateMemory(ctx context.Context, userID, id, text string) error {
	return s.memoryChange(ctx, userID, id, func(tx *sql.Tx) error {
		return oneRow(tx.ExecContext(ctx, `UPDATE OR REPLACE memories SET text = ?, suggested = 0 WHERE id = ? AND user_id = ?`, cleanMemory(text), id, userID))
	})
}

func (s *Store) DeleteMemory(ctx context.Context, userID, id string) error {
	return s.memoryChange(ctx, userID, id, func(tx *sql.Tx) error {
		return oneRow(tx.ExecContext(ctx, `DELETE FROM memories WHERE id = ? AND user_id = ?`, id, userID))
	})
}

// ListMemories önce önerileri, sonra en yeniden eskiye onaylı hatıraları verir.
func (s *Store) ListMemories(ctx context.Context, userID string) ([]Memory, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, text, suggested, created_at FROM memories WHERE user_id = ? ORDER BY suggested DESC, created_at DESC, rowid DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Text, &m.Suggested, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func cleanMemory(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > MaxMemory {
		text = string(r[:MaxMemory])
	}
	return text
}

// memoryText sohbette kullanılacak hatıraları tek metin yapar; hafızasız sohbette boştur.
func (s *Store) memoryText(ctx context.Context, userID, chatID string) (string, error) {
	c, err := s.GetChat(ctx, userID, chatID)
	if err != nil || c.MemoryOff {
		return "", err
	}
	list, err := s.ListMemories(ctx, userID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	left := maxMemoryText
	for _, m := range list {
		if m.Suggested {
			continue
		}
		if left -= utf8.RuneCountInString(m.Text) + 3; left < 0 {
			break
		}
		b.WriteString("- " + m.Text + "\n")
	}
	if b.Len() == 0 {
		return "", nil
	}
	return "Kullanıcının hatırlamanı istedikleri (gerekmedikçe anma):\n" + b.String(), nil
}
