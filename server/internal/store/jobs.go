package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
)

// Görevin durumları.
const (
	JobPlanning    = "planning"
	JobWaitingPlan = "waiting_plan"
	JobRunning     = "running"
	JobPaused      = "paused"
	JobReporting   = "reporting"
	JobComplete    = "complete"
	JobFailed      = "failed"
	JobCancelled   = "cancelled"
)

type Job struct {
	ID           string          `json:"id"`
	UserID       string          `json:"-"`
	ChatID       string          `json:"chatId"`
	Kind         string          `json:"kind"`
	Goal         string          `json:"goal"`
	Model        string          `json:"model"`
	AskPlan      bool            `json:"-"`
	Status       string          `json:"status"`
	Reason       string          `json:"reason,omitempty"`
	LimitMinutes int             `json:"limitMinutes"` // uzatmalar dahil
	LimitCalls   int             `json:"limitCalls"`
	Extended     int             `json:"-"`
	SpentMs      int64           `json:"spentMs"`
	Calls        int             `json:"calls"`
	ReportID     string          `json:"reportId,omitempty"`
	Review       json.RawMessage `json:"review,omitempty"`
	Steps        []JobStep       `json:"steps"`
	CreatedAt    int64           `json:"createdAt"`
	FinishedAt   int64           `json:"finishedAt,omitempty"`
	ScheduleID   string          `json:"-"`
	DueAt        int64           `json:"dueAt,omitempty"` // okunurken yalnızca geç başladıysa dolu
	FileID       string          `json:"-"`
	ArtifactID   string          `json:"artifactId,omitempty"` // araştırma raporu
}

// Late görevin zamanından belirgin biçimde sonra başladığını söyler.
func (j Job) Late() bool { return j.DueAt > 0 && j.CreatedAt-j.DueAt > 10*60_000 }

type JobStep struct {
	N         int    `json:"n"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	MessageID string `json:"messageId,omitempty"`
}

func (s *Store) AddJob(ctx context.Context, j Job) (Job, error) {
	j.ID, j.CreatedAt, j.Steps = rand.Text(), now(), []JobStep{}
	return j, s.change(ctx, func(tx *sql.Tx) (string, error) {
		_, err := tx.ExecContext(ctx, `INSERT INTO jobs (id, user_id, chat_id, kind, goal, model, ask_plan, status, limit_minutes, limit_calls, created_at, schedule_id, due_at, file_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			j.ID, j.UserID, j.ChatID, j.Kind, j.Goal, j.Model, j.AskPlan, j.Status, j.LimitMinutes, j.LimitCalls, j.CreatedAt, j.ScheduleID, j.DueAt, j.FileID)
		return j.ChatID, err
	})
}

func (s *Store) jobs(ctx context.Context, where string, args ...any) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.user_id, j.chat_id, j.kind, j.goal, j.model, j.ask_plan, j.status, j.reason, j.limit_minutes * (j.extended + 1), j.limit_calls * (j.extended + 1), j.extended, j.spent_ms, j.report_id, j.review, j.created_at, coalesce(j.finished_at, 0), j.schedule_id, j.due_at, j.file_id, coalesce((SELECT id FROM artifacts WHERE id = j.artifact_id), ''),
		(SELECT count(*) FROM tool_calls t JOIN messages m ON m.id = t.message_id WHERE m.chat_id = j.chat_id AND t.created_at >= j.created_at),
		(SELECT coalesce(json_group_array(json_object('n', n, 'title', title, 'status', status, 'messageId', message_id) ORDER BY n), '[]') FROM job_steps WHERE job_id = j.id)
		FROM jobs j JOIN chats c ON c.id = j.chat_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		var review, steps string
		if err := rows.Scan(&j.ID, &j.UserID, &j.ChatID, &j.Kind, &j.Goal, &j.Model, &j.AskPlan, &j.Status, &j.Reason, &j.LimitMinutes, &j.LimitCalls, &j.Extended, &j.SpentMs, &j.ReportID, &review, &j.CreatedAt, &j.FinishedAt, &j.ScheduleID, &j.DueAt, &j.FileID, &j.ArtifactID, &j.Calls, &steps); err != nil {
			return nil, err
		}
		if !j.Late() {
			j.DueAt = 0
		}
		if review != "" {
			j.Review = json.RawMessage(review)
		}
		if err := json.Unmarshal([]byte(steps), &j.Steps); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// Jobs görevleri en yeniden eskiye verir; sohbeti çöpte olanlar görünmez.
func (s *Store) Jobs(ctx context.Context, userID string) ([]Job, error) {
	return s.jobs(ctx, `j.user_id = ? AND c.deleted_at IS NULL ORDER BY j.created_at DESC, j.rowid DESC LIMIT 100`, userID)
}

func (s *Store) Job(ctx context.Context, userID, id string) (Job, error) {
	list, err := s.jobs(ctx, `j.user_id = ? AND j.id = ?`, userID, id)
	if err != nil || len(list) == 0 {
		return Job{}, errors.Join(err, ErrNotFound)
	}
	return list[0], nil
}

// ChatJob sohbetin görevidir; yoksa nil.
func (s *Store) ChatJob(ctx context.Context, userID, chatID string) (*Job, error) {
	list, err := s.jobs(ctx, `j.user_id = ? AND j.chat_id = ? ORDER BY j.created_at DESC LIMIT 1`, userID, chatID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// UnfinishedJobs servis kapanırken süren görevlerdir.
func (s *Store) UnfinishedJobs(ctx context.Context) ([]Job, error) {
	return s.jobs(ctx, `j.status IN ('planning', 'running', 'reporting') ORDER BY j.created_at`)
}

// SetJob görevin durumunu değiştirir; bitiren durumlar bitiş anını da yazar.
func (s *Store) SetJob(ctx context.Context, id, status, reason string) error {
	return s.changeJob(ctx, id, `status = ?2, reason = ?3, finished_at = CASE WHEN ?2 IN ('complete', 'failed', 'cancelled') THEN ?4 END`, status, reason, now())
}

// ExtendJob sınırı bir kat daha uzatır.
func (s *Store) ExtendJob(ctx context.Context, id string) error {
	return s.changeJob(ctx, id, `extended = extended + 1`)
}

func (s *Store) SpendJob(ctx context.Context, id string, ms int64) error {
	return s.changeJob(ctx, id, `spent_ms = spent_ms + ?2`, ms)
}

func (s *Store) SetJobReport(ctx context.Context, id, messageID string) error {
	return s.changeJob(ctx, id, `report_id = ?2`, messageID)
}

func (s *Store) SetJobReview(ctx context.Context, id string, review []byte) error {
	return s.changeJob(ctx, id, `review = ?2`, string(review))
}

func (s *Store) SetJobArtifact(ctx context.Context, id, artifactID string) error {
	return s.changeJob(ctx, id, `artifact_id = ?2`, artifactID)
}

func (s *Store) changeJob(ctx context.Context, id, set string, args ...any) error {
	return s.change(ctx, func(tx *sql.Tx) (chatID string, err error) {
		err = tx.QueryRowContext(ctx, `UPDATE jobs SET `+set+` WHERE id = ?1 RETURNING chat_id`, append([]any{id}, args...)...).Scan(&chatID)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		return chatID, err
	})
}

// SetJobPlan bekleyen adımların yerine yenilerini koyar.
func (s *Store) SetJobPlan(ctx context.Context, id string, steps []string) error {
	return s.change(ctx, func(tx *sql.Tx) (chatID string, err error) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM job_steps WHERE job_id = ?`, id); err != nil {
			return "", err
		}
		for i, title := range steps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO job_steps (job_id, n, title) VALUES (?, ?, ?)`, id, i+1, title); err != nil {
				return "", err
			}
		}
		err = tx.QueryRowContext(ctx, `SELECT chat_id FROM jobs WHERE id = ?`, id).Scan(&chatID)
		return chatID, err
	})
}

func (s *Store) SetJobStep(ctx context.Context, id string, step JobStep) error {
	return s.change(ctx, func(tx *sql.Tx) (chatID string, err error) {
		if err := oneRow(tx.ExecContext(ctx, `UPDATE job_steps SET status = ?, message_id = ? WHERE job_id = ? AND n = ?`, step.Status, step.MessageID, id, step.N)); err != nil {
			return "", err
		}
		err = tx.QueryRowContext(ctx, `SELECT chat_id FROM jobs WHERE id = ?`, id).Scan(&chatID)
		return chatID, err
	})
}

// MessageRun cevabın son durumudur.
func (s *Store) MessageRun(ctx context.Context, userID, messageID string) (Run, error) {
	var id string
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM runs WHERE message_id = ? AND user_id = ?`, messageID, userID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return Run{}, ErrNotFound
	} else if err != nil {
		return Run{}, err
	}
	return s.GetRun(ctx, userID, id)
}
