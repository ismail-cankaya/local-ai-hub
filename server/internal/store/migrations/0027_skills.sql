-- Beceriler (ADR-0037). Mesaj, seçilen becerinin o günkü halini taşır.
CREATE TABLE skills (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id),
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    steps       TEXT NOT NULL,
    auto        INTEGER NOT NULL DEFAULT 0, -- model kendisi seçebilir
    created_at  INTEGER NOT NULL
);
ALTER TABLE messages ADD COLUMN skill TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN skill_steps TEXT NOT NULL DEFAULT '';
