package store

import (
	"context"
	"crypto/rand"
)

type EvalRun struct {
	Kind         string `json:"-"` // exam ya da tools
	Model        string `json:"model"`
	Passed       int    `json:"passed"`
	Total        int    `json:"total"`
	OutputTokens int    `json:"outputTokens"`
	DurationMS   int64  `json:"durationMs"`
	CreatedAt    int64  `json:"createdAt"`
	Answers      string `json:"-"`
}

func (s *Store) SaveEvalRun(ctx context.Context, userID string, r EvalRun) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO eval_runs (id, user_id, kind, model, passed, total, output_tokens, duration_ms, answers, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, rand.Text(), userID, r.Kind, r.Model, r.Passed, r.Total, r.OutputTokens, r.DurationMS, r.Answers, now())
	return err
}

// LatestEvalRuns her modelin o türdeki son sınamasını, en başarılıdan başlayarak döner.
func (s *Store) LatestEvalRuns(ctx context.Context, userID, kind string) ([]EvalRun, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT model, passed, total, output_tokens, duration_ms, created_at FROM (
			SELECT *, row_number() OVER (PARTITION BY model ORDER BY created_at DESC, rowid DESC) AS n FROM eval_runs WHERE user_id = ? AND kind = ?
		) WHERE n = 1 ORDER BY 1.0 * passed / total DESC, duration_ms`, userID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EvalRun{}
	for rows.Next() {
		var r EvalRun
		if err := rows.Scan(&r.Model, &r.Passed, &r.Total, &r.OutputTokens, &r.DurationMS, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
