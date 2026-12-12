CREATE TABLE exception_cases (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    layer TEXT NOT NULL,
    type TEXT NOT NULL,
    reason_code TEXT NOT NULL,
    severity TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open',
    entity_type TEXT NOT NULL,
    entity_id UUID NOT NULL,
    amount_minor BIGINT,
    currency CHAR(3) NOT NULL,
    assignee_id UUID,
    run_id UUID,
    opened_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    due_at TIMESTAMPTZ,
    resolved_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    resolution_type TEXT,
    resolution_note TEXT,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT exception_cases_layer_check CHECK (layer IN ('payment', 'settlement', 'bank')),
    CONSTRAINT exception_cases_type_check CHECK (length(btrim(type)) > 0),
    CONSTRAINT exception_cases_reason_check CHECK (length(btrim(reason_code)) > 0),
    CONSTRAINT exception_cases_severity_check CHECK (severity IN ('critical', 'high', 'medium', 'low')),
    CONSTRAINT exception_cases_status_check CHECK (status IN ('open', 'assigned', 'in_review', 'pending_approval', 'resolved', 'closed', 'reopened')),
    CONSTRAINT exception_cases_entity_type_check CHECK (length(btrim(entity_type)) > 0),
    CONSTRAINT exception_cases_amount_check CHECK (amount_minor IS NULL OR amount_minor >= 0),
    CONSTRAINT exception_cases_currency_check CHECK (char_length(currency) = 3)
);

CREATE INDEX exception_cases_org_status_idx
    ON exception_cases (organization_id, status, severity, due_at);
CREATE INDEX exception_cases_entity_idx
    ON exception_cases (organization_id, entity_type, entity_id);
