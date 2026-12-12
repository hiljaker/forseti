ALTER TABLE sessions
    DROP CONSTRAINT IF EXISTS sessions_organization_user_fkey;

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_organization_id_id_key;
