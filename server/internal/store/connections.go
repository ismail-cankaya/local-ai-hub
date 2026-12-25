package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
)

type Connection struct {
	ID      string           `json:"id"`
	Slug    string           `json:"slug"`
	Name    string           `json:"name"`
	Command string           `json:"command,omitempty"`
	Args    []string         `json:"args,omitempty"`
	URL     string           `json:"url,omitempty"`
	Secrets string           `json:"-"` // şifreli
	Enabled bool             `json:"enabled"`
	Error   string           `json:"error,omitempty"`
	Tools   []ConnectionTool `json:"tools"`
}

type ConnectionTool struct {
	Name        string          `json:"name"`
	Level       string          `json:"level"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
	Fingerprint string          `json:"fingerprint"`
	Approved    string          `json:"-"`
	Enabled     bool            `json:"enabled"` // onaylanan tanım hâlâ geçerli
	Changed     bool            `json:"changed"` // onaylandıktan sonra tanımı değişti
}

func (s *Store) SaveConnection(ctx context.Context, userID string, c Connection) (Connection, error) {
	args, err := json.Marshal(append([]string{}, c.Args...))
	if err != nil {
		return c, err
	}
	if c.ID == "" {
		c.ID = rand.Text()
		_, err = s.db.ExecContext(ctx, `INSERT INTO connections (id, user_id, slug, name, command, args, url, secrets, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, userID, c.Slug, c.Name, c.Command, string(args), c.URL, c.Secrets, now())
		return c, err
	}
	return c, oneRow(s.db.ExecContext(ctx, `UPDATE connections SET name = ?, command = ?, args = ?, url = ?, secrets = ? WHERE id = ? AND user_id = ?`, c.Name, c.Command, string(args), c.URL, c.Secrets, c.ID, userID))
}

func (s *Store) Connections(ctx context.Context, userID string) ([]Connection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, slug, name, command, args, url, secrets, enabled, error,
		(SELECT coalesce(json_group_array(json_object('name', name, 'level', level, 'description', description, 'parameters', json(parameters), 'fingerprint', fingerprint,
			'enabled', json(iif(approved = fingerprint, 'true', 'false')), 'changed', json(iif(approved NOT IN ('', fingerprint), 'true', 'false'))) ORDER BY name), '[]') FROM connection_tools WHERE connection_id = c.id)
		FROM connections c WHERE user_id = ? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		var args, list string
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Command, &args, &c.URL, &c.Secrets, &c.Enabled, &c.Error, &list); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(args), &c.Args), json.Unmarshal([]byte(list), &c.Tools)); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Connection(ctx context.Context, userID, id string) (Connection, error) {
	all, err := s.Connections(ctx, userID)
	for _, c := range all {
		if c.ID == id {
			return c, nil
		}
	}
	return Connection{}, errors.Join(err, ErrNotFound)
}

// SyncConnection sunucunun şu anki araçlarını yazar; onaylar durur, tanımı değişen araç böylece kapanır.
func (s *Store) SyncConnection(ctx context.Context, id string, tools []ConnectionTool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		names := make([]string, len(tools))
		for i, t := range tools {
			names[i] = t.Name
			if _, err := tx.ExecContext(ctx, `INSERT INTO connection_tools (connection_id, name, level, description, parameters, fingerprint) VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT DO UPDATE SET level = excluded.level, description = excluded.description, parameters = excluded.parameters, fingerprint = excluded.fingerprint`,
				id, t.Name, t.Level, t.Description, string(t.Parameters), t.Fingerprint); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM connection_tools WHERE connection_id = ? AND name NOT IN (SELECT value FROM json_each(?))`, id, jsonList(names)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE connections SET error = '' WHERE id = ?`, id)
		return err
	})
}

func (s *Store) ConnectionFailed(ctx context.Context, id, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE connections SET error = ? WHERE id = ?`, message, id)
	return err
}

func (s *Store) EnableConnection(ctx context.Context, userID, id string, enabled bool) error {
	return oneRow(s.db.ExecContext(ctx, `UPDATE connections SET enabled = ? WHERE id = ? AND user_id = ?`, enabled, id, userID))
}

// ApproveTool aracı, kullanıcının gördüğü tanım hâlâ geçerliyse açar. Boş özet aracı kapatır.
func (s *Store) ApproveTool(ctx context.Context, userID, id, tool, fingerprint string) error {
	err := oneRow(s.db.ExecContext(ctx, `UPDATE connection_tools SET approved = ?1 WHERE connection_id = ?2 AND name = ?3 AND (?1 = '' OR fingerprint = ?1)
		AND EXISTS (SELECT 1 FROM connections WHERE id = ?2 AND user_id = ?4)`, fingerprint, id, tool, userID))
	if errors.Is(err, ErrNotFound) && fingerprint != "" {
		return ErrStale
	}
	return err
}

func (s *Store) DeleteConnection(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM connections WHERE id = ? AND user_id = ?`, id, userID))
}
