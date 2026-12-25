CREATE TABLE users (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

INSERT INTO users (id, name, created_at) VALUES ('local', 'Yerel kullanıcı', unixepoch() * 1000);
