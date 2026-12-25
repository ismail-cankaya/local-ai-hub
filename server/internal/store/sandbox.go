package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

// CallFile aracın ürettiği dosyadır.
type CallFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Size int64  `json:"size"`
	Data []byte `json:"-"`
}

func (s *Store) AddCallFiles(ctx context.Context, callID string, files []CallFile) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for i := range files {
			f := &files[i]
			f.ID, f.Size = rand.Text(), int64(len(f.Data))
			if _, err := tx.ExecContext(ctx, `INSERT INTO call_files (id, call_id, name, mime, data, position) VALUES (?, ?, ?, ?, ?, ?)`, f.ID, callID, f.Name, f.Mime, f.Data, i); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ReadCallFile(ctx context.Context, userID, id string) (f CallFile, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT f.id, f.name, f.mime, f.data FROM call_files f JOIN tool_calls t ON t.id = f.call_id WHERE f.id = ? AND t.user_id = ?`, id, userID).Scan(&f.ID, &f.Name, &f.Mime, &f.Data)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return f, err
}

// ChatFiles sohbetin mesajlarına eklenen dosyalardır, en yeniden eskiye.
func (s *Store) ChatFiles(ctx context.Context, userID, chatID string) (out []File, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+fileColumns+` FROM files f WHERE f.user_id = ? AND f.id IN (SELECT mf.file_id FROM message_files mf JOIN messages m ON m.id = mf.message_id WHERE m.chat_id = ?)
		ORDER BY f.created_at DESC, f.rowid DESC`, userID, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.Name, &f.Size, &f.Parts, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// FileData dosyanın aslıdır; saklanmadıysa boştur.
func (s *Store) FileData(ctx context.Context, fileID string) (data []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT data FROM file_data WHERE file_id = ?`, fileID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return data, err
}
