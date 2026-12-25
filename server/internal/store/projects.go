package store

import (
	"context"
	"crypto/rand"
	"database/sql"
)

type Project struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
	Model        string `json:"model"`
	CollectionID string `json:"collectionId"` // projenin kendi havuzu
}

// SaveProject kimliği boş olanı kendi havuzuyla ekler, dolu olanı değiştirir. folder yalnızca eklerken kullanılır.
func (s *Store) SaveProject(ctx context.Context, userID string, p Project, folder string) (Project, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if p.ID != "" {
			if err := oneRow(tx.ExecContext(ctx, `UPDATE projects SET name = ?, instructions = ?, model = ? WHERE id = ? AND user_id = ?`,
				p.Name, p.Instructions, p.Model, p.ID, userID)); err != nil {
				return err
			}
			return tx.QueryRowContext(ctx, `SELECT id FROM collections WHERE project_id = ?`, p.ID).Scan(&p.CollectionID)
		}
		p.ID, p.CollectionID = rand.Text(), rand.Text()
		if _, err := tx.ExecContext(ctx, `INSERT INTO projects (id, user_id, name, instructions, model, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			p.ID, userID, p.Name, p.Instructions, p.Model, now()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO collections (id, user_id, name, folder, project_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			p.CollectionID, userID, p.Name, folder, p.ID, now())
		return err
	})
	return p, err
}

func (s *Store) ListProjects(ctx context.Context, userID string) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.name, p.instructions, p.model, c.id FROM projects p JOIN collections c ON c.project_id = p.id
		WHERE p.user_id = ? ORDER BY p.created_at, p.rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Instructions, &p.Model, &p.CollectionID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteProject projeyi ve havuzunu siler; sohbetleri projesiz kalır.
func (s *Store) DeleteProject(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		files, err := column(ctx, tx, `SELECT i.file_id FROM collection_items i JOIN collections c ON c.id = i.collection_id WHERE c.project_id = ? AND i.file_id IS NOT NULL`, id)
		if err != nil {
			return err
		}
		if err := oneRow(tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ? AND user_id = ?`, id, userID)); err != nil {
			return err
		}
		return dropFiles(ctx, tx, files)
	})
}

// Pools sohbetin baktığı havuzlardır: Chosen kullanıcının seçtiği, Project projesininki.
type Pools struct{ Chosen, Project string }

func (p Pools) All() (out []string) {
	for _, id := range []string{p.Chosen, p.Project} {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

func (s *Store) ChatPools(ctx context.Context, userID, chatID string) (p Pools, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT coalesce(collection_id, ''), coalesce((SELECT id FROM collections WHERE project_id = c.project_id), '')
		FROM chats c WHERE id = ? AND user_id = ?`, chatID, userID).Scan(&p.Chosen, &p.Project)
	return p, err
}
