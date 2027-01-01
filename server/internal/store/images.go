package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Image struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func (s *Store) AddImage(ctx context.Context, userID, mime string, width, height int, data []byte) (Image, error) {
	img := Image{ID: rand.Text(), Width: width, Height: height}
	_, err := s.db.ExecContext(ctx, `INSERT INTO images (id, user_id, mime, width, height, data, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		img.ID, userID, mime, width, height, data, now())
	return img, err
}

func (s *Store) ReadImage(ctx context.Context, userID, id string) (mime string, data []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT mime, data FROM images WHERE id = ? AND user_id = ?`, id, userID).Scan(&mime, &data)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return mime, data, err
}

const unusedImage = `id NOT IN (SELECT image_id FROM message_images) AND id NOT IN (SELECT image_id FROM pictures WHERE image_id IS NOT NULL) AND id NOT IN (SELECT source_id FROM pictures WHERE source_id IS NOT NULL) AND NOT EXISTS (SELECT 1 FROM artifact_versions WHERE instr(content, '/api/v1/images/' || images.id) > 0)`

// PruneImages verilen andan önce yüklenip hiçbir mesajda, galeride ve belgede kullanılmayan görselleri siler.
func (s *Store) PruneImages(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM images WHERE created_at < ? AND `+unusedImage, before.UnixMilli())
	return err
}

func attachImages(ctx context.Context, tx *sql.Tx, userID, messageID string, images []string) error {
	for i, id := range images {
		if err := oneRow(tx.ExecContext(ctx, `INSERT INTO message_images (message_id, image_id, position) SELECT ?, id, ? FROM images WHERE id = ? AND user_id = ?`,
			messageID, i, id, userID)); err != nil {
			return err
		}
	}
	return nil
}

// parseImages "kimlik:genişlik:yükseklik" listesini okur.
func parseImages(list string) (out []Image, err error) {
	for _, item := range strings.Fields(list) {
		var img Image
		if _, err := fmt.Sscanf(strings.ReplaceAll(item, ":", " "), "%s %d %d", &img.ID, &img.Width, &img.Height); err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}
