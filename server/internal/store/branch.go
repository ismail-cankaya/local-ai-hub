package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

// StartEdit sorunun yeni yazımını eskisinin yanına ekler; eski dal ağaçta kalır.
func (s *Store) StartEdit(ctx context.Context, userID, chatID, messageID, content, model string) (Turn, error) {
	var turn Turn
	err := s.change(ctx, func(tx *sql.Tx) (string, error) {
		if _, err := idleChat(ctx, tx, userID, chatID); err != nil {
			return "", err
		}
		var parent string
		var web, tools bool
		var skill, steps string
		err := tx.QueryRowContext(ctx, `SELECT coalesce(parent_id, ''), web, tools, skill, skill_steps FROM messages WHERE id = ? AND chat_id = ? AND role = 'user'`, messageID, chatID).Scan(&parent, &web, &tools, &skill, &steps)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		user := Message{ID: rand.Text(), ParentID: parent, Role: "user", Content: content, Status: StatusComplete, CreatedAt: now(), Web: web, Tools: tools, Skill: skill, SkillSteps: steps}
		if err := insertMessage(ctx, tx, userID, chatID, user); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO message_images (message_id, image_id, position)
			SELECT ?, image_id, position FROM message_images WHERE message_id = ?`, user.ID, messageID); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO message_files (message_id, file_id, position)
			SELECT ?, file_id, position FROM message_files WHERE message_id = ?`, user.ID, messageID); err != nil {
			return "", err
		}
		turn, err = startRun(ctx, tx, userID, chatID, user.ID, model)
		turn.User = &user
		return chatID, err
	})
	return turn, err
}

// SelectBranch mesajın dalını ekrana getirir ve o dalın en yeni ucuna iner.
func (s *Store) SelectBranch(ctx context.Context, userID, chatID, messageID string) error {
	return s.change(ctx, func(tx *sql.Tx) (string, error) {
		if _, err := idleChat(ctx, tx, userID, chatID); err != nil {
			return "", err
		}
		return chatID, oneRow(tx.ExecContext(ctx, `
			WITH RECURSIVE down (id, depth) AS (
				SELECT id, 0 FROM messages WHERE id = ?1 AND chat_id = ?2
				UNION ALL
				SELECT (SELECT id FROM messages WHERE parent_id = down.id ORDER BY created_at DESC, rowid DESC LIMIT 1), depth + 1
				FROM down WHERE EXISTS (SELECT 1 FROM messages WHERE parent_id = down.id)
			)
			UPDATE chats SET active_leaf_id = (SELECT id FROM down ORDER BY depth DESC LIMIT 1)
			WHERE id = ?2 AND EXISTS (SELECT 1 FROM down)`, messageID, chatID))
	})
}
