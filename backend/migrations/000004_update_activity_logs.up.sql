-- 000004_update_activity_logs.up.sql
-- Allow activity_logs to track workspace, project, and issue-level events

ALTER TABLE activity_logs ALTER COLUMN issue_id DROP NOT NULL;
ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS entity_type VARCHAR(50) DEFAULT 'issue';
ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS entity_id UUID;

CREATE INDEX IF NOT EXISTS idx_activity_logs_entity ON activity_logs(workspace_id, entity_type, entity_id, created_at DESC);
