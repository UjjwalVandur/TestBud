-- +goose Up
-- Generator v2: named rules, stable case keys and spec-derived expectations;
-- richer execution results; project variables for real resource IDs.

ALTER TABLE test_cases
    ADD COLUMN rule_id          character varying(64) NOT NULL DEFAULT '',
    ADD COLUMN name             text                  NOT NULL DEFAULT '',
    ADD COLUMN case_key         character varying(32) NOT NULL DEFAULT '',
    ADD COLUMN expectation_json jsonb;

-- Why a test failed (status mismatch, schema violations, ...) and a short,
-- bounded excerpt of the failing response. Only stored for failures.
ALTER TABLE executions
    ADD COLUMN failure_reasons  jsonb,
    ADD COLUMN response_snippet text NOT NULL DEFAULT '';

ALTER TABLE runs ADD COLUMN skipped integer NOT NULL DEFAULT 0;

-- Schemas created by an older generator are not reused for dedup, so a
-- re-upload regenerates their tests with the current generator.
ALTER TABLE schemas ADD COLUMN generator_version integer NOT NULL DEFAULT 1;

-- Name -> value pairs substituted into generated path/query/header parameters.
ALTER TABLE projects ADD COLUMN variables jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE projects DROP COLUMN IF EXISTS variables;
ALTER TABLE schemas DROP COLUMN IF EXISTS generator_version;
ALTER TABLE runs DROP COLUMN IF EXISTS skipped;
ALTER TABLE executions DROP COLUMN IF EXISTS response_snippet, DROP COLUMN IF EXISTS failure_reasons;
ALTER TABLE test_cases DROP COLUMN IF EXISTS expectation_json, DROP COLUMN IF EXISTS case_key,
    DROP COLUMN IF EXISTS name, DROP COLUMN IF EXISTS rule_id;
