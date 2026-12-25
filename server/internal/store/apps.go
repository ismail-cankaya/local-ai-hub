package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

const callHistory = 30 * 24 * time.Hour

// App yerel modeli kullanan bir uygulamadır (ADR-0036).
type App struct {
	ID         string   `json:"id"`
	UserID     string   `json:"-"`
	Name       string   `json:"name"`
	Models     []string `json:"models"` // boş: hepsi
	Pools      []string `json:"pools"`  // boş: hiçbiri
	DailyLimit int      `json:"dailyLimit"`
	CreatedAt  int64    `json:"createdAt"`
	LastUsedAt int64    `json:"lastUsedAt"`
	Today      int      `json:"today"`
	Failed     int      `json:"failed"` // son 30 günde
	Tokens     int64    `json:"tokens"` // son 30 günde
}

func (a App) MayUse(model string) bool {
	return len(a.Models) == 0 || slices.Contains(a.Models, model)
}

// AppCall tek bir isteğin kaydıdır; metin içermez.
type AppCall struct {
	Kind         string `json:"kind"`
	Model        string `json:"model"`
	ErrorCode    string `json:"errorCode,omitempty"`
	PromptTokens int    `json:"promptTokens"`
	OutputTokens int    `json:"outputTokens"`
	DurationMS   int64  `json:"durationMs"`
	CreatedAt    int64  `json:"createdAt"`
}

func midnight() int64 {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()).UnixMilli()
}

func (s *Store) apps(ctx context.Context, where string, args ...any) ([]App, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.user_id, a.name, a.models, a.pools, a.daily_limit, a.created_at, a.last_used_at,
		(SELECT count(*) FROM app_calls WHERE app_id = a.id AND created_at >= ?),
		(SELECT count(*) FROM app_calls WHERE app_id = a.id AND error_code <> ''),
		(SELECT coalesce(sum(prompt_tokens + output_tokens), 0) FROM app_calls WHERE app_id = a.id)
		FROM apps a WHERE `+where+` ORDER BY a.created_at DESC, a.rowid DESC`, append([]any{midnight()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []App{}
	for rows.Next() {
		var a App
		var models, pools string
		if err := rows.Scan(&a.ID, &a.UserID, &a.Name, &models, &pools, &a.DailyLimit, &a.CreatedAt, &a.LastUsedAt, &a.Today, &a.Failed, &a.Tokens); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(models), &a.Models), json.Unmarshal([]byte(pools), &a.Pools)); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) Apps(ctx context.Context, userID string) ([]App, error) {
	return s.apps(ctx, `a.user_id = ?`, userID)
}

func (s *Store) AppByToken(ctx context.Context, tokenHash string) (App, error) {
	list, err := s.apps(ctx, `a.token_hash = ?`, tokenHash)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return App{}, err
	}
	return list[0], nil
}

// SaveApp ID boşsa verilen anahtarla ekler; doluysa anahtarı değiştirmeden günceller.
func (s *Store) SaveApp(ctx context.Context, a App, tokenHash string) error {
	if a.Models == nil {
		a.Models = []string{}
	}
	if a.Pools == nil {
		a.Pools = []string{}
	}
	models, _ := json.Marshal(a.Models)
	pools, _ := json.Marshal(a.Pools)
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, id := range a.Pools {
			if err := oneRow(tx.ExecContext(ctx, `UPDATE collections SET synced_at = synced_at WHERE id = ? AND user_id = ?`, id, a.UserID)); err != nil {
				return err
			}
		}
		if a.ID != "" {
			return oneRow(tx.ExecContext(ctx, `UPDATE apps SET name = ?, models = ?, pools = ?, daily_limit = ? WHERE id = ? AND user_id = ?`, a.Name, string(models), string(pools), a.DailyLimit, a.ID, a.UserID))
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO apps (id, user_id, name, token_hash, models, pools, daily_limit, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			rand.Text(), a.UserID, a.Name, tokenHash, string(models), string(pools), a.DailyLimit, now())
		return err
	})
}

// AppToday anahtarın bugünkü istek sayısıdır.
func (s *Store) AppToday(ctx context.Context, id string) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM app_calls WHERE app_id = ? AND created_at >= ?`, id, midnight()).Scan(&n)
	return n, err
}

func (s *Store) DeleteApp(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM apps WHERE id = ? AND user_id = ?`, id, userID))
}

// AddAppCall kaydı ekler, eskileri siler. Anahtar bu arada silindiyse bir şey yapmaz.
func (s *Store) AddAppCall(ctx context.Context, appID string, c AppCall) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		t := now()
		if err := oneRow(tx.ExecContext(ctx, `UPDATE apps SET last_used_at = ? WHERE id = ?`, t, appID)); errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO app_calls (app_id, kind, model, error_code, prompt_tokens, output_tokens, duration_ms, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			appID, c.Kind, c.Model, c.ErrorCode, c.PromptTokens, c.OutputTokens, c.DurationMS, t); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM app_calls WHERE app_id = ? AND created_at < ?`, appID, t-callHistory.Milliseconds())
		return err
	})
}

func (s *Store) AppCalls(ctx context.Context, userID, id string, limit int) ([]AppCall, error) {
	list, err := s.apps(ctx, `a.id = ? AND a.user_id = ?`, id, userID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.kind, c.model, c.error_code, c.prompt_tokens, c.output_tokens, c.duration_ms, c.created_at
		FROM app_calls c JOIN apps a ON a.id = c.app_id WHERE a.id = ? AND a.user_id = ? ORDER BY c.created_at DESC, c.rowid DESC LIMIT ?`, id, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppCall{}
	for rows.Next() {
		var c AppCall
		if err := rows.Scan(&c.Kind, &c.Model, &c.ErrorCode, &c.PromptTokens, &c.OutputTokens, &c.DurationMS, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// InPools dosyanın bu havuzlardan birinde olup olmadığını söyler.
func (s *Store) InPools(ctx context.Context, userID, fileID string, pools []string) (bool, error) {
	list, _ := json.Marshal(pools)
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM collection_items i JOIN collections c ON c.id = i.collection_id
		WHERE i.file_id = ? AND c.user_id = ? AND c.id IN (SELECT value FROM json_each(?)))`, fileID, userID, string(list)).Scan(&ok)
	return ok, err
}
