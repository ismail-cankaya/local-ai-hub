CREATE TABLE chats (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users (id),
    title          TEXT NOT NULL,
    model          TEXT NOT NULL,
    active_leaf_id TEXT,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
) STRICT;
CREATE INDEX chats_by_user ON chats (user_id, updated_at DESC);

-- Mesajlar ağaçtır: aynı parent_id'ye bağlı cevaplar birbirinin seçeneğidir.
CREATE TABLE messages (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    chat_id    TEXT NOT NULL REFERENCES chats (id),
    parent_id  TEXT REFERENCES messages (id),
    role       TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    content    TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX messages_by_chat ON messages (chat_id);

CREATE TABLE runs (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id),
    chat_id       TEXT NOT NULL REFERENCES chats (id),
    message_id    TEXT NOT NULL UNIQUE REFERENCES messages (id),
    model         TEXT NOT NULL,
    status        TEXT NOT NULL,
    error_code    TEXT NOT NULL DEFAULT '',
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    started_at    INTEGER NOT NULL,
    finished_at   INTEGER
) STRICT;
-- Bir sohbette aynı anda tek üretim olur.
CREATE UNIQUE INDEX one_running_run_per_chat ON runs (chat_id) WHERE status = 'running';
