-- 000009_user_profile_and_session_meta.down.sql

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.table_constraints
        WHERE table_schema = 'public'
          AND table_name = 'issues'
          AND constraint_name = 'issues_reporter_id_fkey'
    ) THEN
        ALTER TABLE issues DROP CONSTRAINT issues_reporter_id_fkey;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM information_schema.table_constraints
        WHERE table_schema = 'public'
          AND table_name = 'issues'
          AND constraint_name = 'issues_reporter_id_fkey'
    ) THEN
        ALTER TABLE issues
            ADD CONSTRAINT issues_reporter_id_fkey
            FOREIGN KEY (reporter_id) REFERENCES users(id) ON DELETE RESTRICT;
    END IF;
END $$;

ALTER TABLE refresh_tokens
    DROP COLUMN IF EXISTS ip_address,
    DROP COLUMN IF EXISTS user_agent;

ALTER TABLE users
    DROP COLUMN IF EXISTS timezone,
    DROP COLUMN IF EXISTS role_title;
