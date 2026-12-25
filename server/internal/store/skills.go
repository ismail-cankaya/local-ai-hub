package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"unicode/utf8"
)

// maxAutoText kendiliğinden seçilebilen becerilerin tanımlarına bağlamda ayrılan karakterdir (ADR-0037).
const maxAutoText = 1500

var ErrSkillsFull = errors.New("kendiliğinden seçilen becerilerin tanımları çok uzun")

// Skill tekrar kullanılan iş tarifidir.
type Skill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Steps       string `json:"steps"`
	Auto        bool   `json:"auto"`
}

func (s *Store) Skills(ctx context.Context, userID string) ([]Skill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, description, steps, auto FROM skills WHERE user_id = ? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Skill{}
	for rows.Next() {
		var k Skill
		if err := rows.Scan(&k.ID, &k.Name, &k.Description, &k.Steps, &k.Auto); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) Skill(ctx context.Context, userID, id string) (k Skill, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id, name, description, steps, auto FROM skills WHERE id = ? AND user_id = ?`, id, userID).
		Scan(&k.ID, &k.Name, &k.Description, &k.Steps, &k.Auto)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return k, err
}

// SaveSkill kimliği boş olanı ekler, dolu olanı değiştirir.
func (s *Store) SaveSkill(ctx context.Context, userID string, k Skill) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if k.Auto {
			var others int
			if err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(length(name) + length(description)), 0) FROM skills WHERE user_id = ? AND auto AND id <> ?`, userID, k.ID).Scan(&others); err != nil {
				return err
			}
			if others+utf8.RuneCountInString(k.Name+k.Description) > maxAutoText {
				return ErrSkillsFull
			}
		}
		if k.ID != "" {
			return oneRow(tx.ExecContext(ctx, `UPDATE skills SET name = ?, description = ?, steps = ?, auto = ? WHERE id = ? AND user_id = ?`, k.Name, k.Description, k.Steps, k.Auto, k.ID, userID))
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO skills (id, user_id, name, description, steps, auto, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, rand.Text(), userID, k.Name, k.Description, k.Steps, k.Auto, now())
		return err
	})
}

func (s *Store) DeleteSkill(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM skills WHERE id = ? AND user_id = ?`, id, userID))
}
