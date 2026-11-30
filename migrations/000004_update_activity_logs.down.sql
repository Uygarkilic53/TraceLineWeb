-- 000004_update_activity_logs.down.sql
-- Revert activity_logs changes

DROP INDEX IF EXISTS idx_activity_logs_entity;
ALTER TABLE activity_logs DROP COLUMN IF EXISTS entity_id;
ALTER TABLE activity_logs DROP COLUMN IF EXISTS entity_type;
ALTER TABLE activity_logs ALTER COLUMN issue_id SET NOT NULL;
