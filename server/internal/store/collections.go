package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type Collection struct {
	ID        string `json:"id"`
	UserID    string `json:"-"`
	Name      string `json:"name"`
	Folder    string `json:"folder,omitempty"`
	ErrorCode string `json:"errorCode,omitempty"`
	SyncedAt  int64  `json:"syncedAt"`
	Files     int    `json:"files"`
	Failed    int    `json:"failed"`
	Parts     int    `json:"parts"`
	Embedded  int    `json:"embedded"` // anlam araması için hazırlanan bölüm sayısı
}

// Item havuzdaki bir dosyadır; Path klasöre göre yoldur, yüklenen dosyada boştur.
type Item struct {
	ID         string `json:"id"`
	Path       string `json:"path,omitempty"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"modifiedAt"`
	FileID     string `json:"fileId,omitempty"`
	ErrorCode  string `json:"errorCode,omitempty"`
}

// PartHit aramada bulunan dosya bölümüdür.
type PartHit struct {
	PartID int64  `json:"-"`
	FileID string `json:"fileId"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Text   string `json:"text"`
}

// Source cevabın dayandığı numaralı bölümdür.
type Source struct {
	N      int    `json:"n"`
	FileID string `json:"fileId"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Text   string `json:"text"`
	URL    string `json:"url,omitempty"` // yalnızca web sayfasında
}

func (s *Store) AddCollection(ctx context.Context, userID, name, folder string) (Collection, error) {
	c := Collection{ID: rand.Text(), Name: makeTitle(name), Folder: folder}
	_, err := s.db.ExecContext(ctx, `INSERT INTO collections (id, user_id, name, folder, created_at) VALUES (?, ?, ?, ?, ?)`, c.ID, userID, c.Name, folder, now())
	return c, err
}

func (s *Store) RenameCollection(ctx context.Context, userID, id, name string) error {
	return oneRow(s.db.ExecContext(ctx, `UPDATE collections SET name = ? WHERE id = ? AND user_id = ?`, makeTitle(name), id, userID))
}

// ListCollections projelere ait olmayan havuzları verir.
func (s *Store) ListCollections(ctx context.Context, userID string) ([]Collection, error) {
	return s.collections(ctx, `c.user_id = ? AND c.project_id IS NULL`, userID)
}

func (s *Store) GetCollection(ctx context.Context, userID, id string) (Collection, error) {
	list, err := s.collections(ctx, `c.user_id = ? AND c.id = ?`, userID, id)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Collection{}, err
	}
	return list[0], nil
}

// FolderCollections bütün kullanıcıların klasörlü havuzlarını, proje havuzları dahil verir.
func (s *Store) FolderCollections(ctx context.Context) ([]Collection, error) {
	return s.collections(ctx, `c.folder <> ''`)
}

func (s *Store) collections(ctx context.Context, where string, args ...any) ([]Collection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.name, c.folder, c.error_code, c.synced_at,
		(SELECT count(*) FROM collection_items WHERE collection_id = c.id AND file_id IS NOT NULL),
		(SELECT count(*) FROM collection_items WHERE collection_id = c.id AND error_code <> ''),
		(SELECT count(*) FROM collection_items i JOIN file_parts p ON p.file_id = i.file_id WHERE i.collection_id = c.id),
		(SELECT count(*) FROM collection_items i JOIN file_parts p ON p.file_id = i.file_id JOIN part_vectors v ON v.part_id = p.id WHERE i.collection_id = c.id), c.user_id
		FROM collections c WHERE `+where+` ORDER BY c.created_at, c.rowid`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Folder, &c.ErrorCode, &c.SyncedAt, &c.Files, &c.Failed, &c.Parts, &c.Embedded, &c.UserID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CollectionSynced(ctx context.Context, id, errorCode string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE collections SET error_code = ?, synced_at = ? WHERE id = ?`, errorCode, now(), id)
	return err
}

func (s *Store) DeleteCollection(ctx context.Context, userID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		files, err := column(ctx, tx, `SELECT file_id FROM collection_items WHERE collection_id = ? AND file_id IS NOT NULL`, id)
		if err != nil {
			return err
		}
		if err := oneRow(tx.ExecContext(ctx, `DELETE FROM collections WHERE id = ? AND user_id = ? AND project_id IS NULL`, id, userID)); err != nil {
			return err
		}
		return dropFiles(ctx, tx, files)
	})
}

func dropFiles(ctx context.Context, tx *sql.Tx, files []string) error {
	for _, f := range files {
		if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE id = ? AND `+unusedFile, f); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListItems(ctx context.Context, userID, collectionID string) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, i.path, i.name, i.size, i.modified_at, coalesce(i.file_id, ''), i.error_code
		FROM collection_items i JOIN collections c ON c.id = i.collection_id WHERE c.id = ? AND c.user_id = ? ORDER BY i.path, i.name`, collectionID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.Path, &i.Name, &i.Size, &i.ModifiedAt, &i.FileID, &i.ErrorCode); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// PutItem dosyayı havuza koyar; item.ID doluysa eskisinin yerine geçer. Okunamayan dosya bölümsüz ve hata koduyla gelir.
func (s *Store) PutItem(ctx context.Context, userID, collectionID string, item Item, parts []FilePart, data []byte) (Item, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := oneRow(tx.ExecContext(ctx, `UPDATE collections SET synced_at = synced_at WHERE id = ? AND user_id = ?`, collectionID, userID)); err != nil {
			return err
		}
		if item.ID != "" {
			if err := removeItem(ctx, tx, collectionID, item.ID); err != nil {
				return err
			}
		}
		item.ID, item.FileID = rand.Text(), ""
		if len(parts) > 0 {
			f := File{ID: rand.Text(), Name: item.Name, Size: item.Size, CreatedAt: now()}
			if err := insertFile(ctx, tx, userID, f, parts, data); err != nil {
				return err
			}
			if err := indexParts(ctx, tx, f.ID); err != nil {
				return err
			}
			item.FileID = f.ID
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO collection_items (id, collection_id, path, name, size, modified_at, file_id, error_code) VALUES (?, ?, ?, ?, ?, ?, nullif(?, ''), ?)`,
			item.ID, collectionID, item.Path, item.Name, item.Size, item.ModifiedAt, item.FileID, item.ErrorCode)
		return err
	})
	return item, err
}

func indexParts(ctx context.Context, tx *sql.Tx, fileID string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, content FROM file_parts WHERE file_id = ?`, fileID)
	if err != nil {
		return err
	}
	type part struct {
		id   int64
		text string
	}
	var parts []part
	for rows.Next() {
		var p part
		if err := rows.Scan(&p.id, &p.text); err != nil {
			rows.Close()
			return err
		}
		parts = append(parts, p)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, p := range parts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO part_search (rowid, body) VALUES (?, ?)`, p.id, fold(p.text)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteItem(ctx context.Context, userID, collectionID, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := oneRow(tx.ExecContext(ctx, `UPDATE collections SET synced_at = synced_at WHERE id = ? AND user_id = ?`, collectionID, userID)); err != nil {
			return err
		}
		return removeItem(ctx, tx, collectionID, id)
	})
}

func removeItem(ctx context.Context, tx *sql.Tx, collectionID, id string) error {
	files, err := column(ctx, tx, `SELECT file_id FROM collection_items WHERE id = ? AND file_id IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if err := oneRow(tx.ExecContext(ctx, `DELETE FROM collection_items WHERE id = ? AND collection_id = ?`, id, collectionID)); err != nil {
		return err
	}
	return dropFiles(ctx, tx, files)
}

const hitColumns = `p.id, i.file_id, i.name, p.label, p.content`

// inCollections kullanıcının verilen havuzlarını seçer; kimlikler JSON dizisi olarak geçer.
const inCollections = `i.collection_id IN (SELECT id FROM collections WHERE user_id = ? AND id IN (SELECT value FROM json_each(?)))`

func jsonList(ids []string) string {
	b, _ := json.Marshal(ids)
	return string(b)
}

// SearchWords kelimelerden en az birini taşıyan bölümleri en uygunu başta döner.
func (s *Store) SearchWords(ctx context.Context, userID string, collections, words []string, limit int) ([]PartHit, error) {
	if len(words) == 0 {
		return nil, nil
	}
	terms := make([]string, len(words))
	for i, w := range words {
		terms[i] = `"` + w + `"`
		if len([]rune(w)) > 2 {
			terms[i] += `*`
		}
	}
	return s.hits(ctx, `SELECT `+hitColumns+` FROM part_search JOIN file_parts p ON p.id = part_search.rowid JOIN collection_items i ON i.file_id = p.file_id
		WHERE part_search MATCH ? AND `+inCollections+` ORDER BY rank LIMIT ?`, strings.Join(terms, " OR "), userID, jsonList(collections), limit)
}

func (s *Store) PartsByID(ctx context.Context, userID string, collections []string, ids []int64) ([]PartHit, error) {
	list, _ := json.Marshal(ids)
	return s.hits(ctx, `SELECT `+hitColumns+` FROM json_each(?) j JOIN file_parts p ON p.id = j.value JOIN collection_items i ON i.file_id = p.file_id
		WHERE `+inCollections+` ORDER BY j.key`, string(list), userID, jsonList(collections))
}

func (s *Store) hits(ctx context.Context, query string, args ...any) (out []PartHit, err error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h PartHit
		if err := rows.Scan(&h.PartID, &h.FileID, &h.Name, &h.Label, &h.Text); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Unembedded bu modelle henüz vektörü çıkarılmamış bölümleri verir.
func (s *Store) Unembedded(ctx context.Context, model string, limit int) ([]PartHit, error) {
	return s.hits(ctx, `SELECT `+hitColumns+` FROM collection_items i JOIN file_parts p ON p.file_id = i.file_id
		LEFT JOIN part_vectors v ON v.part_id = p.id AND v.model = ? WHERE v.part_id IS NULL ORDER BY p.id LIMIT ?`, model, limit)
}

func (s *Store) SaveVector(ctx context.Context, partID int64, model string, vector []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO part_vectors (part_id, model, vector) SELECT id, ?, ? FROM file_parts WHERE id = ?`, model, vector, partID)
	return err
}

// EachVector havuzlardaki vektörleri sırayla verir; vector yalnızca çağrı sürerken geçerlidir.
func (s *Store) EachVector(ctx context.Context, userID string, collections []string, model string, fn func(partID int64, vector []byte)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT v.part_id, v.vector FROM collection_items i JOIN file_parts p ON p.file_id = i.file_id
		JOIN part_vectors v ON v.part_id = p.id WHERE v.model = ? AND `+inCollections, model, userID, jsonList(collections))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var vector sql.RawBytes
		if err := rows.Scan(&id, &vector); err != nil {
			return err
		}
		fn(id, vector)
	}
	return rows.Err()
}

func (s *Store) SaveSources(ctx context.Context, messageID string, sources []Source) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, x := range sources {
			if _, err := tx.ExecContext(ctx, `INSERT INTO message_sources (message_id, n, file_id, name, label, content, url) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				messageID, x.N, x.FileID, x.Name, x.Label, x.Text, x.URL); err != nil {
				return err
			}
		}
		return nil
	})
}

// SaveSearchQuery cevap için dışarı çıkacak sorguyu kaydeder.
func (s *Store) SaveSearchQuery(ctx context.Context, messageID, query string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET search_query = ? WHERE id = ?`, query, messageID)
	return err
}

const sourcesOf = `(SELECT coalesce(json_group_array(json_object('n', n, 'fileId', file_id, 'name', name, 'label', label, 'text', content, 'url', url) ORDER BY n), '[]')
	FROM message_sources WHERE message_id = m.id)`
