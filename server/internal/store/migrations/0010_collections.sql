CREATE TABLE collections (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    name       TEXT NOT NULL,
    folder     TEXT NOT NULL DEFAULT '',
    error_code TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    synced_at  INTEGER NOT NULL DEFAULT 0
) STRICT;

-- path klasöre göre yoldur, yüklenen dosyada boştur. Okunamayan dosyanın file_id'si boştur.
CREATE TABLE collection_items (
    id            TEXT PRIMARY KEY,
    collection_id TEXT NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    path          TEXT NOT NULL,
    name          TEXT NOT NULL,
    size          INTEGER NOT NULL,
    modified_at   INTEGER NOT NULL,
    file_id       TEXT REFERENCES files (id) ON DELETE SET NULL,
    error_code    TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX collection_items_by_collection ON collection_items (collection_id, path);
CREATE INDEX collection_items_by_file ON collection_items (file_id);

CREATE TABLE part_vectors (
    part_id INTEGER PRIMARY KEY REFERENCES file_parts (id) ON DELETE CASCADE,
    model   TEXT NOT NULL,
    vector  BLOB NOT NULL
) STRICT;

CREATE VIRTUAL TABLE part_search USING fts5 (body, content = '', contentless_delete = 1);
CREATE TRIGGER part_search_delete AFTER DELETE ON file_parts BEGIN
    DELETE FROM part_search WHERE rowid = OLD.id;
END;

ALTER TABLE chats ADD COLUMN collection_id TEXT REFERENCES collections (id) ON DELETE SET NULL;

-- Kaynağın o günkü metni saklanır; dosya sonradan değişse de cevap neye dayandığını gösterir.
CREATE TABLE message_sources (
    message_id TEXT NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    n          INTEGER NOT NULL,
    file_id    TEXT NOT NULL,
    name       TEXT NOT NULL,
    label      TEXT NOT NULL,
    content    TEXT NOT NULL,
    PRIMARY KEY (message_id, n)
) STRICT, WITHOUT ROWID;
