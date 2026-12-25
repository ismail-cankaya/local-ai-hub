CREATE TABLE changes (
    seq       INTEGER PRIMARY KEY AUTOINCREMENT, -- silinen numara yeniden kullanılmaz
    user_id   TEXT NOT NULL REFERENCES users (id),
    kind      TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    UNIQUE (kind, entity_id)
) STRICT;
