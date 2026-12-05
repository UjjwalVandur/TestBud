-- +goose Up
-- Hosts a project has proven it owns (DNS TXT or /.well-known file).
-- In strict target policy, runs may only target verified hosts.

CREATE TABLE target_domains (
    id          uuid                     NOT NULL PRIMARY KEY,
    project_id  uuid                     NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    host        text                     NOT NULL,
    token       text                     NOT NULL,
    verified_at timestamp with time zone,
    created_at  timestamp with time zone NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_target_domains_project_host ON target_domains (project_id, host);

-- +goose Down
DROP TABLE IF EXISTS target_domains;
