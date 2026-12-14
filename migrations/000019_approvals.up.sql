CREATE TABLE approvals (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    entity_type TEXT NOT NULL,
    entity_id UUID NOT NULL,
    requested_by_type TEXT NOT NULL,
    requested_by UUID,
    approved_by_type TEXT,
    approved_by UUID,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending',
    note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at TIMESTAMPTZ,
    CONSTRAINT approvals_entity_type_check CHECK (entity_type IN ('exception', 'manual_match', 'period_reopen')),
    CONSTRAINT approvals_status_check CHECK (status IN ('pending', 'approved', 'rejected')),
    CONSTRAINT approvals_requested_by_type_check CHECK (requested_by_type IN ('system', 'user')),
    CONSTRAINT approvals_approved_by_type_check CHECK (approved_by_type IS NULL OR approved_by_type IN ('system', 'user'))
);

CREATE UNIQUE INDEX approvals_one_pending_entity_idx
    ON approvals (organization_id, entity_type, entity_id)
    WHERE status = 'pending';

CREATE INDEX approvals_organization_idx
    ON approvals (organization_id, status, created_at DESC);
