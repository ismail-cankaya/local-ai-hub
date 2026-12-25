ALTER TABLE messages ADD COLUMN tools INTEGER NOT NULL DEFAULT 0; -- soruda araçlar açıktı
ALTER TABLE eval_runs ADD COLUMN kind TEXT NOT NULL DEFAULT 'exam'; -- exam, tools

-- Denetim kaydı: çalışan, reddedilen ve yarıda kalan her araç çağrısı.
CREATE TABLE tool_calls (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id),
    message_id  TEXT NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    level       TEXT NOT NULL,
    private     INTEGER NOT NULL DEFAULT 0, -- kullanıcının dosyasından içerik okudu
    arguments   TEXT NOT NULL,
    status      TEXT NOT NULL,              -- waiting, running, done, denied, failed, cancelled
    decision    TEXT NOT NULL DEFAULT '',   -- boş: sorulmadı; once, chat, deny
    result      TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    finished_at INTEGER
) STRICT;
CREATE INDEX tool_calls_by_message ON tool_calls (message_id);
CREATE INDEX tool_calls_by_user ON tool_calls (user_id, created_at DESC);

CREATE TABLE tool_grants (
    chat_id TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    tool    TEXT NOT NULL,
    PRIMARY KEY (chat_id, tool)
) STRICT, WITHOUT ROWID;
