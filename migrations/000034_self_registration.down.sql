DROP TABLE organization_join_requests;

ALTER TABLE users
    DROP COLUMN onboarding_version,
    DROP COLUMN onboarding_completed_at;
