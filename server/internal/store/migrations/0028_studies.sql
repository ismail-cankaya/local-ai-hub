-- Ders notundan çalışma setleri (ADR-0043). Set durdukça dosya silinmez.
CREATE TABLE studies (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    file_id    TEXT NOT NULL REFERENCES files (id),
    kind       TEXT NOT NULL CHECK (kind IN ('cards', 'questions', 'summary')),
    model      TEXT NOT NULL,
    wanted     INTEGER NOT NULL,
    dropped    INTEGER NOT NULL DEFAULT 0, -- nota bağlanamadığı için atılan
    status     TEXT NOT NULL,
    error_code TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX studies_by_file ON studies (file_id);
CREATE TABLE study_items (
    study_id TEXT NOT NULL REFERENCES studies (id) ON DELETE CASCADE,
    n        INTEGER NOT NULL,
    question TEXT NOT NULL, -- özette boş
    answer   TEXT NOT NULL,
    options  TEXT NOT NULL, -- JSON; yalnızca soruda
    part     INTEGER NOT NULL, -- dosyanın kaçıncı bölümü
    label    TEXT NOT NULL,
    quote    TEXT NOT NULL, -- nottaki asıl metin
    box      INTEGER NOT NULL DEFAULT 0,
    due_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (study_id, n)
);
