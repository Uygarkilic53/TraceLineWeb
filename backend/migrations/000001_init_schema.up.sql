-- 000001_init_schema.up.sql
-- Traceline v1 PostgreSQL Migration Schema
-- Enforces Multi-Tenant Isolation, Optimistic Concurrency Control (OCC),
-- Fractional Indexing, Atomic Issue Sequences, Refresh Token Security,
-- and Cross-Table Referential Integrity Boundaries.

-- 1. Enable Cryptographic & UUID Extensions
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 2. USERS TABLE
-- Global identity registry for authentication
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(150) NOT NULL,
    avatar_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_users_email UNIQUE (email)
);

CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_lower_email ON users (LOWER(email));

-- 3. REFRESH TOKENS TABLE
-- Opaque session refresh tokens with SHA-256 hash storage, token rotation, and reuse detection
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id UUID NOT NULL,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_hash ON refresh_tokens(token_hash);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family ON refresh_tokens(family_id, revoked_at);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id);

-- 4. WORKSPACES TABLE (Tenants)
-- Root boundary for multi-tenant data isolation
CREATE TABLE IF NOT EXISTS workspaces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    logo_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_workspaces_slug ON workspaces(slug);

-- 5. WORKSPACE MEMBERS TABLE
-- User membership and RBAC roles scoped to workspaces
CREATE TABLE IF NOT EXISTS workspace_members (
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL CHECK (role IN ('owner', 'admin', 'member', 'viewer')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_workspace_members_user ON workspace_members(user_id);
CREATE INDEX IF NOT EXISTS idx_workspace_members_workspace_role ON workspace_members(workspace_id, role);

-- 6. PROJECTS TABLE
-- Scoped to workspace. Maintains atomic issue_seq counter for atomic ENG-42 issue keys.
CREATE TABLE IF NOT EXISTS projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    key VARCHAR(10) NOT NULL CHECK (key ~ '^[A-Z0-9]{2,10}$'),
    description TEXT,
    issue_seq INTEGER NOT NULL DEFAULT 0 CHECK (issue_seq >= 0),
    accent_color VARCHAR(30) NOT NULL DEFAULT '#4F46E5',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_projects_workspace_key UNIQUE (workspace_id, key),
    CONSTRAINT uq_projects_workspace_id UNIQUE (workspace_id, id)
);

CREATE INDEX IF NOT EXISTS idx_projects_workspace_id ON projects(workspace_id, id);

-- 7. COLUMNS TABLE
-- Kanban board columns with fractional ordering (position) and WIP limit constraints.
CREATE TABLE IF NOT EXISTS columns (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name VARCHAR(50) NOT NULL,
    category VARCHAR(20) NOT NULL CHECK (category IN ('backlog', 'unstarted', 'started', 'completed', 'canceled')),
    position DOUBLE PRECISION NOT NULL,
    wip_limit INTEGER NOT NULL DEFAULT 0 CHECK (wip_limit >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_columns_project_id UNIQUE (project_id, id),
    CONSTRAINT uq_columns_project_name UNIQUE (project_id, name)
);

CREATE INDEX IF NOT EXISTS idx_columns_workspace_project_pos ON columns(workspace_id, project_id, position ASC);

-- 8. CYCLES TABLE (Sprints)
-- Time-boxed development cycles with velocity and burndown tracking.
CREATE TABLE IF NOT EXISTS cycles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    start_date TIMESTAMPTZ,
    end_date TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'upcoming' CHECK (status IN ('upcoming', 'active', 'completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_cycles_project_id UNIQUE (project_id, id),
    CONSTRAINT chk_cycles_date_range CHECK (end_date IS NULL OR start_date IS NULL OR end_date >= start_date)
);

CREATE INDEX IF NOT EXISTS idx_cycles_workspace_project ON cycles(workspace_id, project_id, status);

-- 9. ISSUES TABLE
-- Core task entity supporting Fractional Indexing (position), OCC (version),
-- atomic issue numbering (number), due dates, and story point estimates.
-- Enforces compound foreign keys so column and cycle strictly match the issue's project.
CREATE TABLE IF NOT EXISTS issues (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    column_id UUID NOT NULL,
    cycle_id UUID,
    number INTEGER NOT NULL CHECK (number > 0),
    title VARCHAR(255) NOT NULL,
    description TEXT,
    priority VARCHAR(20) NOT NULL DEFAULT 'none' CHECK (priority IN ('urgent', 'high', 'medium', 'low', 'none')),
    assignee_id UUID REFERENCES users(id) ON DELETE SET NULL,
    reporter_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    position DOUBLE PRECISION NOT NULL,
    version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    due_date TIMESTAMPTZ,
    estimate_points INTEGER CHECK (estimate_points >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_issues_project_number UNIQUE (project_id, number),
    CONSTRAINT uq_issues_workspace_id UNIQUE (workspace_id, id),
    CONSTRAINT fk_issues_project_column FOREIGN KEY (project_id, column_id) REFERENCES columns(project_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_issues_project_cycle FOREIGN KEY (project_id, cycle_id) REFERENCES cycles(project_id, id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_issues_workspace_project_col ON issues(workspace_id, project_id, column_id, position ASC);
CREATE INDEX IF NOT EXISTS idx_issues_workspace_id ON issues(workspace_id, id);
CREATE INDEX IF NOT EXISTS idx_issues_workspace_cycle ON issues(workspace_id, cycle_id);
CREATE INDEX IF NOT EXISTS idx_issues_workspace_assignee ON issues(workspace_id, assignee_id);
CREATE INDEX IF NOT EXISTS idx_issues_workspace_priority ON issues(workspace_id, priority);

-- 10. LABELS TABLE
CREATE TABLE IF NOT EXISTS labels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name VARCHAR(50) NOT NULL,
    color_hex VARCHAR(7) NOT NULL DEFAULT '#6B7280' CHECK (color_hex ~* '^#[0-9A-Fa-f]{6}$'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_labels_workspace_name UNIQUE (workspace_id, name),
    CONSTRAINT uq_labels_workspace_id UNIQUE (workspace_id, id)
);

CREATE INDEX IF NOT EXISTS idx_labels_workspace ON labels(workspace_id);

-- 11. ISSUE_LABELS TABLE (Many-to-Many join)
-- Multi-tenant compound foreign keys ensure issue and label belong to the same workspace.
CREATE TABLE IF NOT EXISTS issue_labels (
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id UUID NOT NULL,
    label_id UUID NOT NULL,
    PRIMARY KEY (issue_id, label_id),
    CONSTRAINT fk_issue_labels_workspace_issue FOREIGN KEY (workspace_id, issue_id) REFERENCES issues(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT fk_issue_labels_workspace_label FOREIGN KEY (workspace_id, label_id) REFERENCES labels(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_issue_labels_workspace ON issue_labels(workspace_id, label_id);

-- 12. ACTIVITY_LOGS TABLE
-- Audit history and card comments with structured JSONB metadata
CREATE TABLE IF NOT EXISTS activity_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id UUID NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action_type VARCHAR(50) NOT NULL,
    body TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_activity_logs_workspace_issue ON activity_logs(workspace_id, issue_id, created_at DESC);

-- 13. Automatic updated_at timestamp triggers
CREATE OR REPLACE FUNCTION trigger_set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE OR REPLACE TRIGGER trg_workspaces_updated_at
    BEFORE UPDATE ON workspaces
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE OR REPLACE TRIGGER trg_projects_updated_at
    BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE OR REPLACE TRIGGER trg_columns_updated_at
    BEFORE UPDATE ON columns
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE OR REPLACE TRIGGER trg_cycles_updated_at
    BEFORE UPDATE ON cycles
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE OR REPLACE TRIGGER trg_issues_updated_at
    BEFORE UPDATE ON issues
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();

CREATE OR REPLACE TRIGGER trg_labels_updated_at
    BEFORE UPDATE ON labels
    FOR EACH ROW EXECUTE FUNCTION trigger_set_updated_at();
