package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type Study struct {
	ID        string `json:"id"`
	FileID    string `json:"fileId"`
	FileName  string `json:"fileName"`
	Kind      string `json:"kind"` // cards, questions ya da summary
	Model     string `json:"model"`
	Wanted    int    `json:"wanted"`
	Count     int    `json:"count"`
	Due       int    `json:"due"` // şimdi tekrar edilecek
	Dropped   int    `json:"dropped"`
	Status    string `json:"status"`
	ErrorCode string `json:"errorCode,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// StudyItem notta Part bölümündeki Quote metnine dayanır.
type StudyItem struct {
	N        int      `json:"n"`
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Options  []string `json:"options,omitempty"`
	Part     int      `json:"part"`
	Label    string   `json:"label"`
	Quote    string   `json:"quote"`
	Box      int      `json:"box"`
	DueAt    int64    `json:"dueAt"`
}

// studyGaps bilinen maddenin yeniden sorulacağı aralıklardır.
var studyGaps = []time.Duration{0, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour, 16 * 24 * time.Hour, 35 * 24 * time.Hour}

func (s *Store) AddStudy(ctx context.Context, userID, fileID, kind, model string, wanted int) (Study, error) {
	id := rand.Text()
	if err := oneRow(s.db.ExecContext(ctx, `INSERT INTO studies (id, user_id, file_id, kind, model, wanted, status, created_at)
		SELECT ?, user_id, id, ?, ?, ?, ?, ? FROM files WHERE id = ? AND user_id = ?`, id, kind, model, wanted, StatusRunning, now(), fileID, userID)); err != nil {
		return Study{}, err
	}
	return s.GetStudy(ctx, userID, id)
}

func (s *Store) ListStudies(ctx context.Context, userID string) ([]Study, error) {
	return s.studies(ctx, `s.user_id = ? ORDER BY s.created_at DESC, s.rowid DESC`, userID)
}

func (s *Store) GetStudy(ctx context.Context, userID, id string) (Study, error) {
	list, err := s.studies(ctx, `s.user_id = ? AND s.id = ?`, userID, id)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Study{}, err
	}
	return list[0], nil
}

func (s *Store) studies(ctx context.Context, where string, args ...any) ([]Study, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.file_id, f.name, s.kind, s.model, s.wanted, (SELECT count(*) FROM study_items WHERE study_id = s.id),
		(SELECT count(*) FROM study_items WHERE study_id = s.id AND due_at <= ?), s.dropped, s.status, s.error_code, s.created_at
		FROM studies s JOIN files f ON f.id = s.file_id WHERE `+where, append([]any{now()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Study{}
	for rows.Next() {
		var x Study
		if err := rows.Scan(&x.ID, &x.FileID, &x.FileName, &x.Kind, &x.Model, &x.Wanted, &x.Count, &x.Due, &x.Dropped, &x.Status, &x.ErrorCode, &x.CreatedAt); err != nil {
			return nil, err
		}
		if x.Kind == "summary" {
			x.Due = 0
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// StudyItems yalnızca GetStudy ile sahibi doğrulanmış set için çağrılır.
func (s *Store) StudyItems(ctx context.Context, id string) ([]StudyItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT n, question, answer, options, part, label, quote, box, due_at FROM study_items WHERE study_id = ? ORDER BY n`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudyItem{}
	for rows.Next() {
		var x StudyItem
		var options string
		if err := rows.Scan(&x.N, &x.Question, &x.Answer, &options, &x.Part, &x.Label, &x.Quote, &x.Box, &x.DueAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(options), &x.Options); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SetStudyItems bulunan maddeleri notun sırasıyla yazar.
func (s *Store) SetStudyItems(ctx context.Context, id string, items []StudyItem, dropped int) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := oneRow(tx.ExecContext(ctx, `UPDATE studies SET dropped = ? WHERE id = ?`, dropped, id)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM study_items WHERE study_id = ?`, id); err != nil {
			return err
		}
		for i, x := range items {
			options, err := json.Marshal(x.Options)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO study_items (study_id, n, question, answer, options, part, label, quote) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				id, i+1, x.Question, x.Answer, string(options), x.Part, x.Label, x.Quote); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) FinishStudy(ctx context.Context, id, status, errorCode string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE studies SET status = ?, error_code = ? WHERE id = ?`, status, errorCode, id)
	return err
}

// ReviewStudy bilinen maddeyi sonraki aralığa atar, bilinmeyeni başa alır.
func (s *Store) ReviewStudy(ctx context.Context, userID, id string, n int, known bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var box int
		err := tx.QueryRowContext(ctx, `SELECT i.box FROM study_items i JOIN studies s ON s.id = i.study_id WHERE s.id = ? AND s.user_id = ? AND i.n = ? AND s.kind <> 'summary' AND s.status <> 'running'`, id, userID, n).Scan(&box)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if known {
			box = min(box+1, len(studyGaps)-1)
		} else {
			box = 0
		}
		_, err = tx.ExecContext(ctx, `UPDATE study_items SET box = ?, due_at = ? WHERE study_id = ? AND n = ?`, box, now()+studyGaps[box].Milliseconds(), id, n)
		return err
	})
}

// DeleteStudy seti ve başka yerde kullanılmayan notunu siler.
func (s *Store) DeleteStudy(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		files, err := column(ctx, tx, `SELECT file_id FROM studies WHERE id = ? AND user_id = ?`, id, userID)
		if err != nil {
			return err
		}
		if err := oneRow(tx.ExecContext(ctx, `DELETE FROM studies WHERE id = ? AND user_id = ?`, id, userID)); err != nil {
			return err
		}
		return dropFiles(ctx, tx, files)
	})
}
