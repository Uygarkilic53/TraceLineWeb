-- 000006_add_comments_table.down.sql

DROP TRIGGER IF EXISTS trg_comments_updated_at ON comments;
DROP INDEX IF EXISTS idx_comments_workspace_issue;
DROP TABLE IF EXISTS comments;
