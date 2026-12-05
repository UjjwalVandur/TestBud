-- +goose Up
-- Baseline: reproduces the schema previously created by GORM AutoMigrate.
-- Every statement is idempotent so this applies cleanly to databases that
-- were already created by AutoMigrate as well as to fresh databases.

CREATE TABLE IF NOT EXISTS users (
    id         uuid                     NOT NULL PRIMARY KEY,
    email      text                     NOT NULL,
    clerk_id   text                     NOT NULL,
    created_at timestamp with time zone NOT NULL,
    api_key    text                     NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_api_key  ON users (api_key);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_clerk_id ON users (clerk_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email    ON users (email);

CREATE TABLE IF NOT EXISTS schemas (
    id               uuid                     NOT NULL PRIMARY KEY,
    project_id       uuid                     NOT NULL,
    version          text                     NOT NULL,
    raw_bytes        bytea                    NOT NULL,
    schema_hash      text                     NOT NULL,
    open_api_version text                     NOT NULL,
    uploaded_at      timestamp with time zone NOT NULL,
    uploaded_by      uuid                     NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_schemas_project_id  ON schemas (project_id);
CREATE INDEX IF NOT EXISTS idx_schemas_schema_hash ON schemas (schema_hash);

CREATE TABLE IF NOT EXISTS endpoints (
    id                   uuid    NOT NULL PRIMARY KEY,
    schema_id            uuid    NOT NULL,
    method               text    NOT NULL,
    path                 text    NOT NULL,
    endpoint_hash        text    NOT NULL,
    auth_required        boolean NOT NULL,
    parameters_json      jsonb   NOT NULL,
    request_schema_json  jsonb   NOT NULL,
    response_schema_json jsonb   NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_endpoints_endpoint_hash ON endpoints (endpoint_hash);
CREATE INDEX IF NOT EXISTS idx_endpoints_schema_id     ON endpoints (schema_id);

CREATE TABLE IF NOT EXISTS test_cases (
    id              uuid                     NOT NULL PRIMARY KEY,
    endpoint_id     uuid                     NOT NULL,
    category        character varying(20)    NOT NULL,
    payload_json    jsonb                    NOT NULL,
    expected_status bigint                   NOT NULL,
    generated_at    timestamp with time zone NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_test_cases_endpoint_category ON test_cases (endpoint_id, category);

CREATE TABLE IF NOT EXISTS executions (
    id            uuid                     NOT NULL PRIMARY KEY,
    test_case_id  uuid                     NOT NULL,
    actual_status bigint                   NOT NULL,
    response_ms   bigint                   NOT NULL,
    passed        boolean                  NOT NULL,
    ran_at        timestamp with time zone NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_executions_ran_at       ON executions (ran_at);
CREATE INDEX IF NOT EXISTS idx_executions_test_case_id ON executions (test_case_id);

CREATE TABLE IF NOT EXISTS coverage_reports (
    id            uuid                     NOT NULL PRIMARY KEY,
    schema_id     uuid                     NOT NULL,
    endpoint_pct  numeric(5,2)             NOT NULL,
    category_json jsonb                    NOT NULL,
    generated_at  timestamp with time zone NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_coverage_reports_schema_id ON coverage_reports (schema_id);

-- Foreign keys (named exactly as GORM named them).
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_schemas_uploaded_by_user') THEN
        ALTER TABLE schemas ADD CONSTRAINT fk_schemas_uploaded_by_user
            FOREIGN KEY (uploaded_by) REFERENCES users (id) ON DELETE RESTRICT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_schemas_endpoints') THEN
        ALTER TABLE endpoints ADD CONSTRAINT fk_schemas_endpoints
            FOREIGN KEY (schema_id) REFERENCES schemas (id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_endpoints_test_cases') THEN
        ALTER TABLE test_cases ADD CONSTRAINT fk_endpoints_test_cases
            FOREIGN KEY (endpoint_id) REFERENCES endpoints (id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_executions_test_case') THEN
        ALTER TABLE executions ADD CONSTRAINT fk_executions_test_case
            FOREIGN KEY (test_case_id) REFERENCES test_cases (id) ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_coverage_reports_schema') THEN
        ALTER TABLE coverage_reports ADD CONSTRAINT fk_coverage_reports_schema
            FOREIGN KEY (schema_id) REFERENCES schemas (id) ON DELETE CASCADE;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- The baseline is never rolled back automatically (it would drop all data).
SELECT 1;
