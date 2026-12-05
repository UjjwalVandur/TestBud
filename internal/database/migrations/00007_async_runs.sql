-- +goose Up
-- Asynchronous runs: runs are queued, executed in the background, report
-- progress, and can be cancelled.

ALTER TABLE runs ADD COLUMN planned_total integer NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN queued_at timestamp with time zone;
UPDATE runs SET queued_at = started_at;
ALTER TABLE runs ALTER COLUMN queued_at SET NOT NULL;
ALTER TABLE runs ALTER COLUMN queued_at SET DEFAULT now();

-- One active (queued or running) run per user.
DROP INDEX IF EXISTS idx_runs_one_running_per_user;
CREATE UNIQUE INDEX idx_runs_one_active_per_user ON runs (triggered_by) WHERE status IN ('queued', 'running');

-- +goose Down
DROP INDEX IF EXISTS idx_runs_one_active_per_user;
CREATE UNIQUE INDEX idx_runs_one_running_per_user ON runs (triggered_by) WHERE status = 'running';
ALTER TABLE runs DROP COLUMN IF EXISTS queued_at;
ALTER TABLE runs DROP COLUMN IF EXISTS planned_total;
