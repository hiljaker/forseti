ALTER TABLE users
    ADD CONSTRAINT users_organization_id_id_key UNIQUE (organization_id, id);

ALTER TABLE sessions
    ADD CONSTRAINT sessions_organization_user_fkey
    FOREIGN KEY (organization_id, user_id)
    REFERENCES users (organization_id, id)
    ON DELETE CASCADE;
