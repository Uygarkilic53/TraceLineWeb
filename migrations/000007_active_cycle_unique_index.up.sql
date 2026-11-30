-- 000007_active_cycle_unique_index.up.sql
-- Enforce at most one active cycle per project within a workspace.

CREATE UNIQUE INDEX IF NOT EXISTS uq_cycles_one_active_per_project
    ON cycles (workspace_id, project_id)
    WHERE status = 'active';
