ALTER TABLE issues
    ADD COLUMN IF NOT EXISTS archived_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_issues_workspace_project_archived
    ON issues(workspace_id, project_id, archived_at);
