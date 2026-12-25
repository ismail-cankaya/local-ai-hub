CREATE TABLE assistants (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id),
    name         TEXT NOT NULL,
    instructions TEXT NOT NULL,
    model        TEXT NOT NULL, -- boşsa seçili model kullanılır
    created_at   INTEGER NOT NULL
) STRICT;

ALTER TABLE chats ADD COLUMN assistant_id TEXT REFERENCES assistants (id) ON DELETE SET NULL;

CREATE TABLE prompts (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    title      TEXT NOT NULL,
    content    TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX messages_by_parent ON messages (parent_id);
