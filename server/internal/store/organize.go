package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"slices"
	"strings"
)

type Folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ChatPatch yalnızca dolu alanları değiştirir; FolderID boş metinse sohbet klasörden çıkar.
type ChatPatch struct {
	Title    *string   `json:"title"`
	Pinned   *bool     `json:"pinned"`
	FolderID *string   `json:"folderId"`
	Tags     *[]string `json:"tags"`
	// CollectionID boş metinse sohbet havuza bakmaz.
	CollectionID *string `json:"collectionId"`
	ProjectID    *string `json:"projectId"`
}

func (s *Store) UpdateChat(ctx context.Context, userID, id string, p ChatPatch) error {
	return s.change(ctx, func(tx *sql.Tx) (string, error) {
		if _, err := getChat(ctx, tx, userID, id); err != nil {
			return "", err
		}
		if p.Title != nil {
			if title := makeTitle(*p.Title); title != "" {
				if _, err := tx.ExecContext(ctx, `UPDATE chats SET title = ? WHERE id = ?`, title, id); err != nil {
					return "", err
				}
			}
		}
		if p.Pinned != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE chats SET pinned = ? WHERE id = ?`, *p.Pinned, id); err != nil {
				return "", err
			}
		}
		if p.FolderID != nil {
			res, err := tx.ExecContext(ctx, `UPDATE chats SET folder_id = nullif(?1, '') WHERE id = ?2
				AND (?1 = '' OR EXISTS (SELECT 1 FROM folders WHERE id = ?1 AND user_id = ?3))`, *p.FolderID, id, userID)
			if err := oneRow(res, err); err != nil {
				return "", err
			}
		}
		if p.CollectionID != nil {
			res, err := tx.ExecContext(ctx, `UPDATE chats SET collection_id = nullif(?1, '') WHERE id = ?2
				AND (?1 = '' OR EXISTS (SELECT 1 FROM collections WHERE id = ?1 AND user_id = ?3 AND project_id IS NULL))`, *p.CollectionID, id, userID)
			if err := oneRow(res, err); err != nil {
				return "", err
			}
		}
		if p.ProjectID != nil {
			res, err := tx.ExecContext(ctx, `UPDATE chats SET project_id = nullif(?1, '') WHERE id = ?2
				AND (?1 = '' OR EXISTS (SELECT 1 FROM projects WHERE id = ?1 AND user_id = ?3))`, *p.ProjectID, id, userID)
			if err := oneRow(res, err); err != nil {
				return "", err
			}
		}
		if p.Tags != nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM chat_tags WHERE chat_id = ?`, id); err != nil {
				return "", err
			}
			for _, tag := range cleanTags(*p.Tags) {
				if _, err := tx.ExecContext(ctx, `INSERT INTO chat_tags (chat_id, tag) VALUES (?, ?)`, id, tag); err != nil {
					return "", err
				}
			}
		}
		return id, nil
	})
}

func cleanTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		// Virgül etiketleri ayırır.
		t = strings.Join(strings.Fields(strings.ReplaceAll(t, ",", " ")), " ")
		if r := []rune(t); len(r) > 30 {
			t = string(r[:30])
		}
		if t != "" && !slices.Contains(out, t) && len(out) < 20 {
			out = append(out, t)
		}
	}
	return out
}

func oneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) TrashChat(ctx context.Context, userID, id string) error {
	return s.change(ctx, func(tx *sql.Tx) (string, error) {
		if _, err := idleChat(ctx, tx, userID, id); err != nil {
			return "", err
		}
		_, err := tx.ExecContext(ctx, `UPDATE chats SET deleted_at = ? WHERE id = ?`, now(), id)
		return id, err
	})
}

func (s *Store) RestoreChat(ctx context.Context, userID, id string) error {
	return s.change(ctx, func(tx *sql.Tx) (string, error) {
		return id, oneRow(tx.ExecContext(ctx, `UPDATE chats SET deleted_at = NULL WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`, id, userID))
	})
}

// DeleteChat yalnızca çöp kutusundaki sohbeti kalıcı siler.
func (s *Store) DeleteChat(ctx context.Context, userID, id string) error {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := oneRow(tx.ExecContext(ctx, `INSERT OR REPLACE INTO changes (user_id, kind, entity_id)
			SELECT user_id, 'chat', id FROM chats WHERE id = ? AND user_id = ? AND deleted_at IS NOT NULL`, id, userID)); err != nil {
			return err
		}
		files, err := column(ctx, tx, `SELECT DISTINCT file_id FROM message_files JOIN messages ON id = message_id WHERE chat_id = ?`, id)
		if err != nil {
			return err
		}
		// Dalların paylaştığı görsel de sohbetle birlikte gider; başka sohbette kullanılan kalır.
		for _, q := range []string{`DELETE FROM images WHERE id IN (SELECT image_id FROM message_images JOIN messages ON id = message_id WHERE chat_id = ?1)
				AND id NOT IN (SELECT image_id FROM message_images JOIN messages ON id = message_id WHERE chat_id <> ?1)`,
			`DELETE FROM search WHERE chat_id = ?`, `DELETE FROM runs WHERE chat_id = ?`,
			`DELETE FROM messages WHERE chat_id = ?`, `DELETE FROM chats WHERE id = ?`} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		return dropFiles(ctx, tx, files)
	})
	if err == nil {
		s.notify()
	}
	return err
}

// column tek sütunlu bir sorgunun satırlarını döner.
func column(ctx context.Context, tx *sql.Tx, query string, args ...any) (out []string, err error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (s *Store) AddFolder(ctx context.Context, userID, name string) (Folder, error) {
	f := Folder{ID: rand.Text(), Name: makeTitle(name)}
	_, err := s.db.ExecContext(ctx, `INSERT INTO folders (id, user_id, name, created_at) VALUES (?, ?, ?, ?)`, f.ID, userID, f.Name, now())
	return f, err
}

func (s *Store) RenameFolder(ctx context.Context, userID, id, name string) error {
	return oneRow(s.db.ExecContext(ctx, `UPDATE folders SET name = ? WHERE id = ? AND user_id = ?`, makeTitle(name), id, userID))
}

func (s *Store) DeleteFolder(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM folders WHERE id = ? AND user_id = ?`, id, userID))
}

func (s *Store) ListFolders(ctx context.Context, userID string) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM folders WHERE user_id = ? ORDER BY created_at, rowid`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
