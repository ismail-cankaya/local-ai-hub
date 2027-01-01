package store

import (
	"context"
	"strconv"
)

const contextKey = "context:" // ardından modelin adı

// ContextTokens model için seçilen bağlam uzunluğudur; seçilmediyse 0.
func (s *Store) ContextTokens(ctx context.Context, model string) (int, error) {
	v, err := s.Setting(ctx, contextKey+model)
	n, _ := strconv.Atoi(v)
	return n, err
}

// SetContextTokens uzunluğu yazar; 0 varsayılana döner.
func (s *Store) SetContextTokens(ctx context.Context, model string, tokens int) error {
	if tokens == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, contextKey+model)
		return err
	}
	return s.SetSetting(ctx, contextKey+model, strconv.Itoa(tokens))
}
