CREATE TABLE connections (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    slug       TEXT NOT NULL,            -- araç adlarının başına gelir
    name       TEXT NOT NULL,
    command    TEXT NOT NULL DEFAULT '', -- yerel program; boşsa uzak
    args       TEXT NOT NULL DEFAULT '[]',
    url        TEXT NOT NULL DEFAULT '',
    secrets    TEXT NOT NULL DEFAULT '', -- DPAPI ile şifreli JSON: ortam değişkeni ya da HTTP başlığı
    enabled    INTEGER NOT NULL DEFAULT 1,
    error      TEXT NOT NULL DEFAULT '', -- son bağlanma denemesinin hatası
    created_at INTEGER NOT NULL,
    UNIQUE (user_id, slug)
) STRICT;

CREATE TABLE connection_tools (
    connection_id TEXT NOT NULL REFERENCES connections (id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    level         TEXT NOT NULL,
    description   TEXT NOT NULL,
    parameters    TEXT NOT NULL,
    fingerprint   TEXT NOT NULL,            -- sunucunun şu anki tanımının özeti
    approved      TEXT NOT NULL DEFAULT '', -- kullanıcının açarken gördüğü tanımın özeti
    PRIMARY KEY (connection_id, name)
) STRICT, WITHOUT ROWID;
