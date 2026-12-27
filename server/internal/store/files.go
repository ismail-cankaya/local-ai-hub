package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type File struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Parts     int    `json:"parts"`
	CreatedAt int64  `json:"createdAt"`
}

type FilePart struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Ready önceden hazırlanmış bağlamdır; sohbetin geçmişi modele gitmez.
type Ready struct {
	Query   string // doluysa bu sorgu aranır, Block ve Sources açılan sayfalardan gelir
	Block   string
	Sources []Source
}

// Attachments mesaja eklenen görsel ve dosyaların kimlikleridir.
type Attachments struct {
	ID            string // istemcinin ürettiği mesaj kimliği; aynısı ikinci kez kaydedilmez
	Images, Files []string
	Web           bool   // cevaptan önce internette aranır
	Tools         bool   // model araç çağırabilir
	Skill         Skill  // soruya özel iş tarifi; ID değil içeriği kaydedilir
	Notify        bool   // cevap kısa sürse de bildirim bırakır; kaydedilmez
	Spoken        bool   // cevap sesli okunacak; kaydedilmez
	Quiet         bool   // bitince bildirim bırakmaz; kaydedilmez
	Ready         *Ready // doluysa bağlam aranmaz, yalnızca bu verilir; kaydedilmez
}

const fileColumns = `f.id, f.name, f.size, (SELECT count(*) FROM file_parts WHERE file_id = f.id), f.created_at`

// unusedFile hiçbir yere bağlı olmayan dosyayı tanımlar; dosyayı kullanan her tablo buraya eklenir.
const unusedFile = `id NOT IN (SELECT file_id FROM message_files) AND id NOT IN (SELECT file_id FROM collection_items WHERE file_id IS NOT NULL) AND id NOT IN (SELECT file_id FROM jobs) AND id NOT IN (SELECT file_id FROM studies)`

// AddFile dosyayı ekler; data dosyanın aslıdır, nil ise saklanmaz.
func (s *Store) AddFile(ctx context.Context, userID, name string, size int64, parts []FilePart, data []byte) (File, error) {
	f := File{ID: rand.Text(), Name: name, Size: size, Parts: len(parts), CreatedAt: now()}
	return f, s.tx(ctx, func(tx *sql.Tx) error { return insertFile(ctx, tx, userID, f, parts, data) })
}

func insertFile(ctx context.Context, tx *sql.Tx, userID string, f File, parts []FilePart, data []byte) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO files (id, user_id, name, size, created_at) VALUES (?, ?, ?, ?, ?)`,
		f.ID, userID, f.Name, f.Size, f.CreatedAt); err != nil {
		return err
	}
	if data != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO file_data (file_id, data) VALUES (?, ?)`, f.ID, data); err != nil {
			return err
		}
	}
	for i, p := range parts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO file_parts (file_id, position, label, content) VALUES (?, ?, ?, ?)`, f.ID, i, p.Label, p.Text); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ReadFile(ctx context.Context, userID, id string) (f File, parts []FilePart, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM files f WHERE f.id = ? AND f.user_id = ?`, id, userID).
		Scan(&f.ID, &f.Name, &f.Size, &f.Parts, &f.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return f, nil, ErrNotFound
	}
	if err != nil {
		return f, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT label, content FROM file_parts WHERE file_id = ? ORDER BY position`, id)
	if err != nil {
		return f, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p FilePart
		if err := rows.Scan(&p.Label, &p.Text); err != nil {
			return f, nil, err
		}
		parts = append(parts, p)
	}
	return f, parts, rows.Err()
}

func attachFiles(ctx context.Context, tx *sql.Tx, userID, messageID string, files []string) error {
	for i, id := range files {
		if err := oneRow(tx.ExecContext(ctx, `INSERT INTO message_files (message_id, file_id, position) SELECT ?, id, ? FROM files WHERE id = ? AND user_id = ?`,
			messageID, i, id, userID)); err != nil {
			return err
		}
	}
	return nil
}

// filesOf bir mesajın dosyalarını JSON olarak seçen alt sorgudur.
const filesOf = `(SELECT coalesce(json_group_array(json_object('id', f.id, 'name', f.name, 'size', f.size, 'createdAt', f.created_at,
	'parts', (SELECT count(*) FROM file_parts WHERE file_id = f.id)) ORDER BY mf.position), '[]')
	FROM message_files mf JOIN files f ON f.id = mf.file_id WHERE mf.message_id = m.id)`

func parseFiles(list string) (out []File, err error) {
	if list == "[]" {
		return nil, nil
	}
	return out, json.Unmarshal([]byte(list), &out)
}

// PruneUploads verilen andan önce yüklenip hiçbir yere eklenmemiş görsel ve dosyaları siler.
func (s *Store) PruneUploads(ctx context.Context, before time.Time) error {
	return errors.Join(s.PruneImages(ctx, before), func() error {
		_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE created_at < ? AND `+unusedFile, before.UnixMilli())
		return err
	}())
}
