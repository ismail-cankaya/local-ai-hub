-- Proje klasörünün kopyasında çalışılan sohbetler; dosyalar veri klasöründedir.
CREATE TABLE workspaces (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id),
    chat_id       TEXT NOT NULL UNIQUE REFERENCES chats (id) ON DELETE CASCADE,
    folder        TEXT NOT NULL,
    setup_command TEXT NOT NULL,
    test_command  TEXT NOT NULL,
    skipped       INTEGER NOT NULL, -- kopyalanmayan dosya ve klasör sayısı
    created_at    INTEGER NOT NULL
) STRICT;
