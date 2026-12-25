package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

type Device struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CreatedAt  int64  `json:"createdAt"`
	LastSeenAt int64  `json:"lastSeenAt"`
}

func (s *Store) AddDevice(ctx context.Context, userID, name, tokenHash string) error {
	t := now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO devices (id, user_id, name, token_hash, created_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
		rand.Text(), userID, name, tokenHash, t, t)
	return err
}

// DeviceByToken iptal edilmemiş cihazı bulur; son görülme zamanını dakikada en çok bir kez yazar.
func (s *Store) DeviceByToken(ctx context.Context, tokenHash string) (d Device, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id, name, created_at, last_seen_at FROM devices WHERE token_hash = ? AND revoked_at IS NULL`, tokenHash).
		Scan(&d.ID, &d.Name, &d.CreatedAt, &d.LastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	if t := now(); err == nil && t-d.LastSeenAt > 60_000 {
		_, err = s.db.ExecContext(ctx, `UPDATE devices SET last_seen_at = ? WHERE id = ?`, t, d.ID)
	}
	return d, err
}

func (s *Store) ListDevices(ctx context.Context, userID string) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, created_at, last_seen_at FROM devices
		WHERE user_id = ? AND revoked_at IS NULL ORDER BY created_at DESC, rowid DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.Name, &d.CreatedAt, &d.LastSeenAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) RevokeDevice(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE devices SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, now(), id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Setting kayıt yoksa boş metin döner.
func (s *Store) Setting(ctx context.Context, key string) (v string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return v, err
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
