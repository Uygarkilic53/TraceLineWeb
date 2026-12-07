-- 000009_user_profile_and_session_meta.up.sql

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS role_title VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS timezone VARCHAR(64) NOT NULL DEFAULT 'UTC';

ALTER TABLE refresh_tokens
    ADD COLUMN IF NOT EXISTS user_agent TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ip_address VARCHAR(64) NOT NULL DEFAULT '';

ALTER TABLE issues
    ALTER COLUMN reporter_id DROP NOT NULL;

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
        FROM information_schema.table_constraints tc
        JOIN information_schema.key_column_usage kcu
          ON tc.constraint_name = kcu.constraint_name
         AND tc.table_schema = kcu.table_schema
        JOIN information_schema.referential_constraints rc
          ON tc.constraint_name = rc.constraint_name
         AND tc.constraint_schema = rc.constraint_schema
        WHERE tc.table_schema = 'public'
          AND tc.table_name = 'issues'
          AND kcu.column_name = 'reporter_id'
          AND rc.delete_rule = 'SET NULL'
    ) THEN
        ALTER TABLE issues
            ADD CONSTRAINT issues_reporter_id_fkey
            FOREIGN KEY (reporter_id) REFERENCES users(id) ON DELETE SET NULL;
    END IF;
END $$;
