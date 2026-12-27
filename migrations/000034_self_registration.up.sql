ALTER TABLE users
    ADD COLUMN onboarding_completed_at TIMESTAMPTZ,
    ADD COLUMN onboarding_version INT NOT NULL DEFAULT 0;

-- User yang sudah ada sebelum onboarding diperkenalkan tidak perlu melihat
-- tour secara retroaktif. User baru (seed maupun registrasi) mulai dari 0.
UPDATE users
SET onboarding_completed_at = now(),
    onboarding_version = 1;

CREATE TABLE organization_join_requests (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    email CITEXT NOT NULL,
    name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    assigned_role TEXT,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    reviewed_by UUID REFERENCES users (id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    CONSTRAINT organization_join_requests_status_check CHECK (status IN ('pending', 'approved', 'rejected')),
    CONSTRAINT organization_join_requests_role_check CHECK (assigned_role IS NULL OR assigned_role IN ('analyst', 'supervisor', 'admin')),
    CONSTRAINT organization_join_requests_role_status_check CHECK (
        (status = 'approved' AND assigned_role IS NOT NULL)
        OR (status <> 'approved' AND assigned_role IS NULL)
    ),
    CONSTRAINT organization_join_requests_email_check CHECK (length(btrim(email)) > 0),
    CONSTRAINT organization_join_requests_name_check CHECK (length(btrim(name)) > 0)
);

CREATE UNIQUE INDEX organization_join_requests_pending_email_key
    ON organization_join_requests (organization_id, email)
    WHERE status = 'pending';

CREATE INDEX organization_join_requests_org_status_idx
    ON organization_join_requests (organization_id, status, requested_at);
