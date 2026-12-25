CREATE TABLE folders (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    name       TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

ALTER TABLE chats ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chats ADD COLUMN folder_id TEXT REFERENCES folders (id) ON DELETE SET NULL;
ALTER TABLE chats ADD COLUMN deleted_at INTEGER;

CREATE TABLE chat_tags (
    chat_id TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (chat_id, tag)
) STRICT, WITHOUT ROWID;

-- Metin 'ı' ve 'İ' harfleri 'i' yapılarak dizinlenir; başlık satırında message_id boştur (ADR-0013).
CREATE VIRTUAL TABLE search USING fts5 (body, chat_id UNINDEXED, message_id UNINDEXED, tokenize = 'unicode61 remove_diacritics 2');
INSERT INTO search (body, chat_id, message_id)
    SELECT replace(replace(content, 'ı', 'i'), 'İ', 'i'), chat_id, id FROM messages WHERE content <> '';
INSERT INTO search (body, chat_id, message_id)
    SELECT replace(replace(title, 'ı', 'i'), 'İ', 'i'), id, '' FROM chats WHERE title <> '';

CREATE TRIGGER search_question AFTER INSERT ON messages WHEN NEW.role = 'user' BEGIN
    INSERT INTO search (body, chat_id, message_id) VALUES (replace(replace(NEW.content, 'ı', 'i'), 'İ', 'i'), NEW.chat_id, NEW.id);
END;
CREATE TRIGGER search_answer AFTER UPDATE OF status ON runs WHEN OLD.status = 'running' AND NEW.status <> 'running' BEGIN
    INSERT INTO search (body, chat_id, message_id)
        SELECT replace(replace(content, 'ı', 'i'), 'İ', 'i'), chat_id, id FROM messages WHERE id = NEW.message_id AND content <> '';
END;
CREATE TRIGGER search_title AFTER UPDATE OF title ON chats WHEN OLD.title <> NEW.title BEGIN
    DELETE FROM search WHERE chat_id = NEW.id AND message_id = '';
    INSERT INTO search (body, chat_id, message_id) VALUES (replace(replace(NEW.title, 'ı', 'i'), 'İ', 'i'), NEW.id, '');
END;
