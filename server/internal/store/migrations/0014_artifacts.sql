CREATE TABLE artifacts (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    chat_id    TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    language   TEXT NOT NULL, -- markdown, html, mermaid, csv ya da bir programlama dili
    created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX artifacts_by_chat ON artifacts (chat_id, created_at);

-- note: sürümü doğuran istek; elle düzenlemede boştur.
CREATE TABLE artifact_versions (
    artifact_id TEXT NOT NULL REFERENCES artifacts (id) ON DELETE CASCADE,
    n           INTEGER NOT NULL,
    content     TEXT NOT NULL,
    note        TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (artifact_id, n)
) STRICT, WITHOUT ROWID;
