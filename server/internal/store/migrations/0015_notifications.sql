CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY AUTOINCREMENT, -- istemci kaldığı yeri bununla bilir, silinen numara yeniden kullanılmaz
    user_id    TEXT NOT NULL REFERENCES users (id),
    chat_id    TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    status     TEXT NOT NULL,
    model      TEXT NOT NULL,
    body       TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
CREATE INDEX notifications_by_user ON notifications (user_id, id);
CREATE INDEX notifications_by_chat ON notifications (chat_id);
