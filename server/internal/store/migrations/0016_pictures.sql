CREATE TABLE pictures (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id),
    status      TEXT NOT NULL, -- queued, running, complete, cancelled, interrupted, failed
    prompt      TEXT NOT NULL,
    model       TEXT NOT NULL,
    width       INTEGER NOT NULL,
    height      INTEGER NOT NULL,
    seed        INTEGER NOT NULL, -- aynı ayar ve tohum aynı görseli verir
    image_id    TEXT REFERENCES images (id),
    error_code  TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
) STRICT;
CREATE INDEX pictures_by_user ON pictures (user_id, created_at DESC);
CREATE INDEX pictures_by_image ON pictures (image_id);
