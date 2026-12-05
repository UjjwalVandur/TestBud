-- +goose Up
-- Projects become first-class, owned resources. Previously project_id was a
-- free-floating UUID that any user could write into.

CREATE TABLE projects (
    id         uuid                     NOT NULL PRIMARY KEY,
    owner_id   uuid                     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text                     NOT NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now()
);
CREATE INDEX idx_projects_owner_id ON projects (owner_id);
CREATE UNIQUE INDEX idx_projects_owner_name ON projects (owner_id, lower(name));

-- Backfill: each existing project_id becomes a project owned by its earliest uploader.
INSERT INTO projects (id, owner_id, name, created_at)
SELECT DISTINCT ON (project_id)
       project_id, uploaded_by, 'Project ' || left(project_id::text, 8), uploaded_at
FROM schemas
ORDER BY project_id, uploaded_at;

-- Schemas that another user uploaded into someone else's project_id (possible
-- before ownership existed) are moved into a separate project owned by their
-- uploader, so tenants' data is no longer mixed.
CREATE TEMP TABLE project_remap ON COMMIT DROP AS
SELECT s.project_id AS old_id,
       s.uploaded_by AS owner_id,
       gen_random_uuid() AS new_id,
       min(s.uploaded_at) AS created_at
FROM schemas s
JOIN projects p ON p.id = s.project_id
WHERE s.uploaded_by <> p.owner_id
GROUP BY s.project_id, s.uploaded_by;

INSERT INTO projects (id, owner_id, name, created_at)
SELECT new_id, owner_id, 'Project ' || left(old_id::text, 8) || '-' || left(new_id::text, 4), created_at
FROM project_remap;

UPDATE schemas s
SET project_id = r.new_id
FROM project_remap r
WHERE s.project_id = r.old_id AND s.uploaded_by = r.owner_id;

ALTER TABLE schemas
    ADD CONSTRAINT fk_schemas_project FOREIGN KEY (project_id) REFERENCES projects (id) ON DELETE CASCADE;

-- Supports "latest schema" / "predecessor schema" lookups.
CREATE INDEX idx_schemas_project_uploaded_at ON schemas (project_id, uploaded_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_schemas_project_uploaded_at;
ALTER TABLE schemas DROP CONSTRAINT IF EXISTS fk_schemas_project;
DROP TABLE IF EXISTS projects;
