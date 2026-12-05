-- +goose Up
-- A run groups the executions produced by one "execute schema" request.

CREATE TABLE runs (
    id           uuid                     NOT NULL PRIMARY KEY,
    schema_id    uuid                     NOT NULL REFERENCES schemas (id) ON DELETE CASCADE,
    triggered_by uuid                     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_url   text                     NOT NULL,
    status       character varying(20)    NOT NULL,
    total        integer                  NOT NULL DEFAULT 0,
    passed       integer                  NOT NULL DEFAULT 0,
    failed       integer                  NOT NULL DEFAULT 0,
    error        text                     NOT NULL DEFAULT '',
    started_at   timestamp with time zone NOT NULL,
    finished_at  timestamp with time zone
);
CREATE INDEX idx_runs_schema_started_at       ON runs (schema_id, started_at DESC);
CREATE INDEX idx_runs_triggered_by_started_at ON runs (triggered_by, started_at DESC);
-- At most one in-flight run per user (also serves "find running runs" scans).
CREATE UNIQUE INDEX idx_runs_one_running_per_user ON runs (triggered_by) WHERE status = 'running';

-- Legacy executions (before runs existed) keep a NULL run_id.
ALTER TABLE executions ADD COLUMN run_id uuid REFERENCES runs (id) ON DELETE CASCADE;
CREATE INDEX idx_executions_run_id ON executions (run_id);

-- +goose Down
DROP INDEX IF EXISTS idx_executions_run_id;
ALTER TABLE executions DROP COLUMN IF EXISTS run_id;
DROP TABLE IF EXISTS runs;
