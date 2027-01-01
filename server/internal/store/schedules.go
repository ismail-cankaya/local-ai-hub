package store

import (
	"context"
	"crypto/rand"
	"database/sql"
)

// Görevi neyin başlattığı.
const (
	Once   = "once"
	Weekly = "weekly"
	OnFile = "folder"
)

type Schedule struct {
	ID       string `json:"id"`
	UserID   string `json:"-"`
	Kind     string `json:"kind"`
	Goal     string `json:"goal"`
	Model    string `json:"model"`
	Minute   int    `json:"minute"`   // günün dakikası
	Weekdays int    `json:"weekdays"` // bit 0 pazar
	Folder   string `json:"folder,omitempty"`
	AllowWeb bool   `json:"allowWeb"`
	Minutes  int    `json:"minutes"`
	Calls    int    `json:"calls"`
	Enabled  bool   `json:"enabled"`
	NextAt   int64  `json:"nextAt,omitempty"`
	Note     string `json:"note,omitempty"`
	LastChat string `json:"lastChatId,omitempty"` // son çalışmanın sohbeti
}

// SeenFile klasörde görülen dosyanın son hâlidir.
type SeenFile struct{ Size, ModifiedAt int64 }

func (s *Store) AddSchedule(ctx context.Context, x Schedule, seen map[string]Item) (Schedule, error) {
	x.ID, x.Enabled = rand.Text(), true
	return x, s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO schedules (id, user_id, kind, goal, model, minute, weekdays, folder, allow_web, limit_minutes, limit_calls, next_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?)`, x.ID, x.UserID, x.Kind, x.Goal, x.Model, x.Minute, x.Weekdays, x.Folder, x.AllowWeb, x.Minutes, x.Calls, x.NextAt, now()); err != nil {
			return err
		}
		return seeFiles(ctx, tx, x.ID, seen)
	})
}

// EditSchedule görevi yeni bilgisiyle yazar. seen nil değilse klasörde görülenler onunla değişir.
func (s *Store) EditSchedule(ctx context.Context, x Schedule, seen map[string]Item) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := oneRow(tx.ExecContext(ctx, `UPDATE schedules SET kind = ?, goal = ?, model = ?, minute = ?, weekdays = ?, folder = ?, allow_web = ?, limit_minutes = ?, limit_calls = ?, next_at = nullif(?, 0), enabled = ?, note = ''
			WHERE id = ? AND user_id = ?`, x.Kind, x.Goal, x.Model, x.Minute, x.Weekdays, x.Folder, x.AllowWeb, x.Minutes, x.Calls, x.NextAt, x.Enabled, x.ID, x.UserID)); err != nil {
			return err
		}
		if seen == nil && x.Kind == OnFile {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM schedule_files WHERE schedule_id = ?`, x.ID); err != nil {
			return err
		}
		return seeFiles(ctx, tx, x.ID, seen)
	})
}

func seeFiles(ctx context.Context, tx *sql.Tx, id string, seen map[string]Item) error {
	for path, f := range seen {
		if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_files (schedule_id, path, size, modified_at) VALUES (?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET size = excluded.size, modified_at = excluded.modified_at`, id, path, f.Size, f.ModifiedAt); err != nil {
			return err
		}
	}
	return nil
}

// SeeFiles dosyaları görülmüş sayar.
func (s *Store) SeeFiles(ctx context.Context, id string, seen map[string]Item) error {
	return s.tx(ctx, func(tx *sql.Tx) error { return seeFiles(ctx, tx, id, seen) })
}

func (s *Store) SeenFiles(ctx context.Context, id string) (map[string]SeenFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, size, modified_at FROM schedule_files WHERE schedule_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SeenFile{}
	for rows.Next() {
		var path string
		var f SeenFile
		if err := rows.Scan(&path, &f.Size, &f.ModifiedAt); err != nil {
			return nil, err
		}
		out[path] = f
	}
	return out, rows.Err()
}

func (s *Store) schedules(ctx context.Context, where string, args ...any) ([]Schedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, user_id, kind, goal, model, minute, weekdays, folder, allow_web, limit_minutes, limit_calls, enabled, coalesce(next_at, 0), note,
		coalesce((SELECT j.chat_id FROM jobs j JOIN chats c ON c.id = j.chat_id WHERE j.schedule_id = schedules.id AND c.deleted_at IS NULL ORDER BY j.created_at DESC, j.rowid DESC LIMIT 1), '')
		FROM schedules WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Schedule{}
	for rows.Next() {
		var x Schedule
		if err := rows.Scan(&x.ID, &x.UserID, &x.Kind, &x.Goal, &x.Model, &x.Minute, &x.Weekdays, &x.Folder, &x.AllowWeb, &x.Minutes, &x.Calls, &x.Enabled, &x.NextAt, &x.Note, &x.LastChat); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) Schedules(ctx context.Context, userID string) ([]Schedule, error) {
	return s.schedules(ctx, `user_id = ? ORDER BY created_at DESC, rowid DESC`, userID)
}

func (s *Store) Schedule(ctx context.Context, userID, id string) (Schedule, error) {
	list, err := s.schedules(ctx, `user_id = ? AND id = ?`, userID, id)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Schedule{}, err
	}
	return list[0], nil
}

// DueSchedules zamanı gelenleri ve bütün klasör görevlerini verir.
func (s *Store) DueSchedules(ctx context.Context, at int64) ([]Schedule, error) {
	return s.schedules(ctx, `enabled AND (kind = 'folder' OR next_at <= ?) ORDER BY next_at`, at)
}

// SetSchedule açıklığı, sıradaki anı ve notu yazar.
func (s *Store) SetSchedule(ctx context.Context, x Schedule) error {
	return oneRow(s.db.ExecContext(ctx, `UPDATE schedules SET enabled = ?, next_at = nullif(?, 0), note = ? WHERE id = ?`, x.Enabled, x.NextAt, x.Note, x.ID))
}

func (s *Store) DeleteSchedule(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM schedules WHERE id = ? AND user_id = ?`, id, userID))
}

// ScheduleState zamanlamanın bitmemiş görevi olup olmadığını ve verilen an için görev açılıp açılmadığını söyler.
func (s *Store) ScheduleState(ctx context.Context, id string, dueAt int64) (busy, started bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM jobs j JOIN chats c ON c.id = j.chat_id WHERE j.schedule_id = ?1 AND c.deleted_at IS NULL AND j.status NOT IN ('complete', 'failed', 'cancelled')),
		EXISTS (SELECT 1 FROM jobs WHERE schedule_id = ?1 AND due_at = ?2 AND ?2 > 0)`, id, dueAt).Scan(&busy, &started)
	return busy, started, err
}
