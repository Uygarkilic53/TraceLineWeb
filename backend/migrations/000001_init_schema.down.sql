-- 000001_init_schema.down.sql
-- Reverse migration for Traceline v1 schema

DROP TRIGGER IF EXISTS trg_labels_updated_at ON labels;
DROP TRIGGER IF EXISTS trg_issues_updated_at ON issues;
DROP TRIGGER IF EXISTS trg_cycles_updated_at ON cycles;
DROP TRIGGER IF EXISTS trg_columns_updated_at ON columns;
DROP TRIGGER IF EXISTS trg_projects_updated_at ON projects;
DROP TRIGGER IF EXISTS trg_workspaces_updated_at ON workspaces;
DROP TRIGGER IF EXISTS trg_users_updated_at ON users;
DROP FUNCTION IF EXISTS trigger_set_updated_at() CASCADE;

DROP TABLE IF EXISTS activity_logs CASCADE;
DROP TABLE IF EXISTS issue_labels CASCADE;
DROP TABLE IF EXISTS labels CASCADE;
DROP TABLE IF EXISTS issues CASCADE;
DROP TABLE IF EXISTS cycles CASCADE;
DROP TABLE IF EXISTS columns CASCADE;
DROP TABLE IF EXISTS projects CASCADE;
DROP TABLE IF EXISTS workspace_members CASCADE;
DROP TABLE IF EXISTS workspaces CASCADE;
DROP TABLE IF EXISTS refresh_tokens CASCADE;
DROP TABLE IF EXISTS users CASCADE;
