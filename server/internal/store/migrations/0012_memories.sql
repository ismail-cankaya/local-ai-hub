CREATE TABLE memories (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    text       TEXT NOT NULL,
    suggested  INTEGER NOT NULL DEFAULT 0, -- 1: kullanıcı henüz onaylamadı, hiçbir isteme girmez
    created_at INTEGER NOT NULL,
    UNIQUE (user_id, text)
) STRICT;

ALTER TABLE chats ADD COLUMN memory_off INTEGER NOT NULL DEFAULT 0;
