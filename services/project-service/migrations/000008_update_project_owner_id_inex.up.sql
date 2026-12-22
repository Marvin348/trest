ALTER TABLE projects
ALTER COLUMN owner_id SET NOT NULL;

CREATE INDEX idx_projects_owner_id
ON projects (owner_id);