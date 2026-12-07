DROP INDEX IF EXISTS idx_issues_workspace_project_archived;
ALTER TABLE issues DROP COLUMN IF EXISTS archived_at;
