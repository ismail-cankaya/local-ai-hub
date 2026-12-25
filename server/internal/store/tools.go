package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
)

// Araç çağrısının durumları; bitenler done, denied, failed ve cancelled'dır.
const (
	CallWaiting   = "waiting"
	CallRunning   = "running"
	CallDone      = "done"
	CallDenied    = "denied"
	CallFailed    = "failed"
	CallCancelled = "cancelled"
)

// ToolCall denetim kaydının bir satırıdır.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Level     string          `json:"level"`
	Private   bool            `json:"private,omitempty"`
	Arguments json.RawMessage `json:"arguments"`
	Status    string          `json:"status"`
	Decision  string          `json:"decision,omitempty"`
	Result    string          `json:"result,omitempty"`
	CreatedAt int64           `json:"createdAt"`
	Files     []CallFile      `json:"files,omitempty"`
	// CanRemember yalnızca beklerken: "bu sohbette hep" denebilir.
	CanRemember bool `json:"canRemember,omitempty"`
	// ChatID yalnızca kayıt listesinde dolu.
	ChatID string `json:"chatId,omitempty"`
}

func (s *Store) AddToolCall(ctx context.Context, userID, messageID string, c ToolCall) (ToolCall, error) {
	c.ID, c.CreatedAt = rand.Text(), now()
	_, err := s.db.ExecContext(ctx, `INSERT INTO tool_calls (id, user_id, message_id, name, level, private, arguments, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, userID, messageID, c.Name, c.Level, c.Private, string(c.Arguments), c.Status, c.CreatedAt)
	return c, err
}

func (s *Store) UpdateToolCall(ctx context.Context, c ToolCall) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tool_calls SET status = ?1, decision = ?2, result = ?3, finished_at = CASE WHEN ?1 IN ('waiting', 'running') THEN NULL ELSE ?4 END WHERE id = ?5`,
		c.Status, c.Decision, c.Result, now(), c.ID)
	return err
}

// ToolCalls son çağrıları en yeniden eskiye verir; before doluysa ondan öncekileri.
func (s *Store) ToolCalls(ctx context.Context, userID string, before int64, limit int) ([]ToolCall, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id, t.name, t.level, t.private, t.arguments, t.status, t.decision, t.result, t.created_at, m.chat_id
		FROM tool_calls t JOIN messages m ON m.id = t.message_id
		WHERE t.user_id = ?1 AND (?2 = 0 OR t.created_at < ?2) ORDER BY t.created_at DESC, t.rowid DESC LIMIT ?3`, userID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ToolCall{}
	for rows.Next() {
		var c ToolCall
		var args string
		if err := rows.Scan(&c.ID, &c.Name, &c.Level, &c.Private, &args, &c.Status, &c.Decision, &c.Result, &c.CreatedAt, &c.ChatID); err != nil {
			return nil, err
		}
		c.Arguments = json.RawMessage(args)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GrantTool(ctx context.Context, chatID, tool string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO tool_grants (chat_id, tool) VALUES (?, ?) ON CONFLICT DO NOTHING`, chatID, tool)
	return err
}

func (s *Store) ToolGranted(ctx context.Context, chatID, tool string) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tool_grants WHERE chat_id = ? AND tool = ?)`, chatID, tool).Scan(&ok)
	return ok, err
}

const callsOf = `(SELECT coalesce(json_group_array(json_object('id', id, 'name', name, 'level', level, 'private', json(iif(private, 'true', 'false')), 'arguments', json(arguments),
	'status', status, 'decision', decision, 'result', result, 'createdAt', created_at,
	'files', json((SELECT json_group_array(json_object('id', f.id, 'name', f.name, 'mime', f.mime, 'size', length(f.data)) ORDER BY f.position) FROM call_files f WHERE f.call_id = tool_calls.id))) ORDER BY created_at, rowid), '[]') FROM tool_calls WHERE message_id = m.id)`
