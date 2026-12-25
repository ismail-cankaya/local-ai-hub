ALTER TABLE messages ADD COLUMN web INTEGER NOT NULL DEFAULT 0;        -- soruda "Web'de ara" işaretliydi
ALTER TABLE messages ADD COLUMN search_query TEXT NOT NULL DEFAULT ''; -- cevap için dışarı çıkan sorgu
ALTER TABLE message_sources ADD COLUMN url TEXT NOT NULL DEFAULT '';
