CREATE TABLE jobs (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id),
    chat_id       TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,             -- task, research
    goal          TEXT NOT NULL,
    model         TEXT NOT NULL,
    ask_plan      INTEGER NOT NULL,
    status        TEXT NOT NULL,             -- planning, waiting_plan, running, paused, reporting, complete, failed, cancelled
    reason        TEXT NOT NULL DEFAULT '',  -- paused: time, calls, stopped; failed: hata kodu
    limit_minutes INTEGER NOT NULL,
    limit_calls   INTEGER NOT NULL,
    extended      INTEGER NOT NULL DEFAULT 0, -- sınır kaç kez uzatıldı
    spent_ms      INTEGER NOT NULL DEFAULT 0,
    report_id     TEXT NOT NULL DEFAULT '',  -- sonucu taşıyan mesaj
    review        TEXT NOT NULL DEFAULT '',  -- kaynak denetimi, JSON
    created_at    INTEGER NOT NULL,
    finished_at   INTEGER
) STRICT;
CREATE INDEX jobs_by_chat ON jobs (chat_id);

CREATE TABLE job_steps (
    job_id     TEXT NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    n          INTEGER NOT NULL,
    title      TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending', -- pending, running, done
    message_id TEXT NOT NULL DEFAULT '',        -- adımın cevabı
    PRIMARY KEY (job_id, n)
) STRICT, WITHOUT ROWID;
