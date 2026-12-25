package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"
)

const StatusQueued = "queued"

// Picture üretilen ya da üretilmeyi bekleyen görseldir.
type Picture struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Prompt     string `json:"prompt"`
	Model      string `json:"model"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Seed       int64  `json:"seed"`
	ImageID    string `json:"imageId,omitempty"`
	ErrorCode  string `json:"errorCode,omitempty"`
	DurationMS int64  `json:"durationMs,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
}

const pictureColumns = `id, status, prompt, model, width, height, seed, COALESCE(image_id, ''), error_code, duration_ms, created_at`

func scanPicture(row interface{ Scan(...any) error }) (p Picture, err error) {
	err = row.Scan(&p.ID, &p.Status, &p.Prompt, &p.Model, &p.Width, &p.Height, &p.Seed, &p.ImageID, &p.ErrorCode, &p.DurationMS, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

// AddPicture görseli sıraya yazar.
func (s *Store) AddPicture(ctx context.Context, userID string, p Picture) (Picture, error) {
	p.ID, p.Status, p.CreatedAt = rand.Text(), StatusQueued, now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO pictures (id, user_id, status, prompt, model, width, height, seed, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, userID, p.Status, p.Prompt, p.Model, p.Width, p.Height, p.Seed, p.CreatedAt)
	return p, err
}

func (s *Store) Picture(ctx context.Context, userID, id string) (Picture, error) {
	return scanPicture(s.db.QueryRowContext(ctx, `SELECT `+pictureColumns+` FROM pictures WHERE id = ? AND user_id = ?`, id, userID))
}

// Pictures en yeniden eskiye listeler; before sıfır değilse ondan eskileri verir.
func (s *Store) Pictures(ctx context.Context, userID string, before int64, limit int) ([]Picture, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+pictureColumns+` FROM pictures WHERE user_id = ? AND (? = 0 OR created_at < ?) ORDER BY created_at DESC, rowid DESC LIMIT ?`, userID, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Picture{}
	for rows.Next() {
		p, err := scanPicture(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) StartPicture(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE pictures SET status = 'running' WHERE id = ?`, id)
	return err
}

// FinishPicture sonucu yazar; png boş değilse görseli de aynı işlemde saklar.
func (s *Store) FinishPicture(ctx context.Context, userID, id, status, errorCode string, took time.Duration, png []byte, width, height int) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var image any
		if len(png) > 0 {
			image = rand.Text()
			if _, err := tx.ExecContext(ctx, `INSERT INTO images (id, user_id, mime, width, height, data, created_at) VALUES (?, ?, 'image/png', ?, ?, ?, ?)`, image, userID, width, height, png, now()); err != nil {
				return err
			}
		}
		return oneRow(tx.ExecContext(ctx, `UPDATE pictures SET status = ?, error_code = ?, duration_ms = ?, image_id = ? WHERE id = ? AND user_id = ?`, status, errorCode, took.Milliseconds(), image, id, userID))
	})
}

// DeletePicture kaydı ve başka yerde kullanılmıyorsa görselini siler.
func (s *Store) DeletePicture(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var image string
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(image_id, '') FROM pictures WHERE id = ? AND user_id = ?`, id, userID).Scan(&image)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM pictures WHERE id = ?`, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM images WHERE id = ? AND `+unusedImage, image)
		return err
	})
}
