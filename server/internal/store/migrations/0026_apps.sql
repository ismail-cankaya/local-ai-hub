-- Uygulama anahtarları ve kullanımları (ADR-0036). İstek metni saklanmaz.
CREATE TABLE apps (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id),
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    models       TEXT NOT NULL DEFAULT '[]', -- boş dizi: hepsi
    pools        TEXT NOT NULL DEFAULT '[]', -- MCP'ye açılan havuzlar; boş dizi: hiçbiri
    daily_limit  INTEGER NOT NULL DEFAULT 0, -- 0: sınırsız
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE app_calls (
    app_id        TEXT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL, -- chat, embeddings, mcp
    model         TEXT NOT NULL,
    error_code    TEXT NOT NULL DEFAULT '',
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    duration_ms   INTEGER NOT NULL,
    created_at    INTEGER NOT NULL
);
CREATE INDEX app_calls_by_app ON app_calls (app_id, created_at);
