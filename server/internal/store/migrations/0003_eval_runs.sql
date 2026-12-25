CREATE TABLE eval_runs (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id),
    model         TEXT NOT NULL,
    passed        INTEGER NOT NULL,
    total         INTEGER NOT NULL,
    output_tokens INTEGER NOT NULL,
    duration_ms   INTEGER NOT NULL,
    answers       TEXT NOT NULL, -- JSON: soru, cevap, sonuç
    created_at    INTEGER NOT NULL
) STRICT;
CREATE INDEX eval_runs_by_model ON eval_runs (user_id, model, created_at DESC);
