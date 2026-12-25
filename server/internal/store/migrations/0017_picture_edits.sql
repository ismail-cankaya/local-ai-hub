ALTER TABLE pictures ADD COLUMN kind TEXT NOT NULL DEFAULT 'create'; -- create, edit, upscale
ALTER TABLE pictures ADD COLUMN source_id TEXT REFERENCES images (id); -- düzenlenen görsel; özgünü hep durur
CREATE INDEX pictures_by_source ON pictures (source_id);
