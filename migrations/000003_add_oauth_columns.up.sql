-- 000003_add_oauth_columns.up.sql
-- Add auth_provider and oauth_id columns to users table for Google and GitHub SSO

ALTER TABLE users ADD COLUMN IF NOT EXISTS auth_provider VARCHAR(50) NOT NULL DEFAULT 'local';
ALTER TABLE users ADD COLUMN IF NOT EXISTS oauth_id VARCHAR(255);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_oauth ON users (auth_provider, oauth_id) WHERE oauth_id IS NOT NULL;
