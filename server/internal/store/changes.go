package store

import (
	"context"
	"database/sql"
	"sync"
)

type Change struct {
	Seq  int64  `json:"seq"`
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// watchers veritabanı değişince uyandırılacak kanallardır.
type watchers struct {
	mu  sync.Mutex
	set map[chan struct{}]struct{}
}

// Watch her değişiklikte uyanan bir kanal verir. Uyanan taraf ChangesAfter ile okur.
func (s *Store) Watch() (wake <-chan struct{}, stop func()) {
	ch := make(chan struct{}, 1)
	s.watchers.mu.Lock()
	defer s.watchers.mu.Unlock()
	if s.watchers.set == nil {
		s.watchers.set = map[chan struct{}]struct{}{}
	}
	s.watchers.set[ch] = struct{}{}
	return ch, func() {
		s.watchers.mu.Lock()
		defer s.watchers.mu.Unlock()
		delete(s.watchers.set, ch)
	}
}

// Wake izleyenleri kayıt değişmeden uyandırır; süren işin bitmesi gibi.
func (s *Store) Wake() { s.notify() }

func (s *Store) notify() {
	s.watchers.mu.Lock()
	defer s.watchers.mu.Unlock()
	for ch := range s.watchers.set {
		select {
		case ch <- struct{}{}:
		default: // zaten uyanacak
		}
	}
}

// change işlemi yürütür, sohbetin değiştiğini aynı işlemde kaydeder ve izleyenleri uyandırır.
func (s *Store) change(ctx context.Context, fn func(*sql.Tx) (chatID string, err error)) error {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		id, err := fn(tx)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO changes (user_id, kind, entity_id) SELECT user_id, 'chat', id FROM chats WHERE id = ?`, id)
		return err
	})
	if err == nil {
		s.notify()
	}
	return err
}

func (s *Store) ChangesAfter(ctx context.Context, userID string, seq int64) ([]Change, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq, kind, entity_id FROM changes WHERE user_id = ? AND seq > ? ORDER BY seq`, userID, seq)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Change{}
	for rows.Next() {
		var c Change
		if err := rows.Scan(&c.Seq, &c.Kind, &c.ID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) LastChange(ctx context.Context) (seq int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(seq), 0) FROM changes`).Scan(&seq)
	return seq, err
}
