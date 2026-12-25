CREATE TABLE file_data (
    file_id TEXT PRIMARY KEY REFERENCES files (id) ON DELETE CASCADE,
    data    BLOB NOT NULL -- tablo dosyalarının aslı; Python'a verilir
) STRICT;

CREATE TABLE call_files (
    id       TEXT PRIMARY KEY,
    call_id  TEXT NOT NULL REFERENCES tool_calls (id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    mime     TEXT NOT NULL,
    data     BLOB NOT NULL,
    position INTEGER NOT NULL
) STRICT;
CREATE INDEX call_files_by_call ON call_files (call_id);
