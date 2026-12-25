CREATE TABLE schedules (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id),
    kind          TEXT NOT NULL,             -- once, weekly, folder
    goal          TEXT NOT NULL,
    model         TEXT NOT NULL,
    minute        INTEGER NOT NULL DEFAULT 0, -- weekly: günün dakikası, yerel saat
    weekdays      INTEGER NOT NULL DEFAULT 0, -- weekly: bit 0 pazar, bit 6 cumartesi
    folder        TEXT NOT NULL DEFAULT '',
    allow_web     INTEGER NOT NULL,
    limit_minutes INTEGER NOT NULL,
    limit_calls   INTEGER NOT NULL,
    enabled       INTEGER NOT NULL DEFAULT 1,
    next_at       INTEGER,                   -- once ve weekly; bitince NULL
    note          TEXT NOT NULL DEFAULT '',  -- son bakışta olan: busy, folder_missing ya da hata kodu
    created_at    INTEGER NOT NULL
) STRICT;

-- Klasörde görülen dosyalar; yalnızca listede olmayanlar görev başlatır.
CREATE TABLE schedule_files (
    schedule_id TEXT NOT NULL REFERENCES schedules (id) ON DELETE CASCADE,
    path        TEXT NOT NULL,
    size        INTEGER NOT NULL,
    modified_at INTEGER NOT NULL,
    PRIMARY KEY (schedule_id, path)
) STRICT, WITHOUT ROWID;

ALTER TABLE jobs ADD COLUMN schedule_id TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN due_at INTEGER NOT NULL DEFAULT 0; -- çalışması gereken an
ALTER TABLE jobs ADD COLUMN file_id TEXT NOT NULL DEFAULT '';  -- görevi başlatan dosya
CREATE INDEX jobs_by_schedule ON jobs (schedule_id, due_at);
