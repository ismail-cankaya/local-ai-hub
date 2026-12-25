-- Kişiler: yetki, sınır ve süre (ADR-0035).
ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'owner';      -- owner, member, guest
ALTER TABLE users ADD COLUMN models TEXT NOT NULL DEFAULT '[]';       -- boş dizi: bütün modeller
ALTER TABLE users ADD COLUMN daily_limit INTEGER NOT NULL DEFAULT 0;  -- 0: sınırsız
ALTER TABLE users ADD COLUMN expires_at INTEGER NOT NULL DEFAULT 0;   -- 0: süresiz

-- Günlük sayım ayrı durur: sohbeti silmek sınırı sıfırlamaz.
CREATE TABLE daily_usage (
    user_id TEXT NOT NULL REFERENCES users (id),
    day     TEXT NOT NULL,
    count   INTEGER NOT NULL,
    PRIMARY KEY (user_id, day)
);

-- Paylaşılan sohbet, paylaşıldığı andaki son mesaja kadar görünür.
CREATE TABLE shares (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    chat_id    TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    leaf_id    TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX shares_by_user ON shares (user_id, created_at DESC);
