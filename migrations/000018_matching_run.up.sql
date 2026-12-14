CREATE TABLE reconciliation_runs (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    period_id UUID,
    layer TEXT NOT NULL DEFAULT 'payment',
    range_from DATE NOT NULL,
    range_to DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued',
    rule_set_hash TEXT NOT NULL,
    expected_total_minor BIGINT NOT NULL DEFAULT 0,
    match_rate NUMERIC(5,2),
    exception_count INT NOT NULL DEFAULT 0,
    error_message TEXT,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    triggered_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_runs_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT reconciliation_runs_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT reconciliation_runs_layer_check CHECK (layer IN ('payment', 'settlement', 'bank')),
    CONSTRAINT reconciliation_runs_status_check CHECK (status IN ('queued', 'running', 'completed', 'failed')),
    CONSTRAINT reconciliation_runs_range_check CHECK (range_to >= range_from),
    CONSTRAINT reconciliation_runs_rule_set_hash_check CHECK (length(btrim(rule_set_hash)) > 0),
    CONSTRAINT reconciliation_runs_expected_total_check CHECK (expected_total_minor >= 0),
    CONSTRAINT reconciliation_runs_match_rate_check CHECK (match_rate IS NULL OR (match_rate >= 0 AND match_rate <= 100)),
    CONSTRAINT reconciliation_runs_exception_count_check CHECK (exception_count >= 0)
);

CREATE INDEX reconciliation_runs_organization_idx
    ON reconciliation_runs (organization_id, provider_account_id, created_at DESC);
CREATE INDEX reconciliation_runs_status_idx
    ON reconciliation_runs (organization_id, status, created_at);

CREATE TABLE run_rule_versions (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    run_id UUID NOT NULL,
    rule_id UUID NOT NULL,
    rule_version INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT run_rule_versions_run_rule_key UNIQUE (run_id, rule_id),
    CONSTRAINT run_rule_versions_run_fkey
        FOREIGN KEY (organization_id, run_id)
        REFERENCES reconciliation_runs (organization_id, id),
    CONSTRAINT run_rule_versions_rule_fkey
        FOREIGN KEY (organization_id, rule_id)
        REFERENCES matching_rules (organization_id, id),
    CONSTRAINT run_rule_versions_version_check CHECK (rule_version > 0)
);

CREATE INDEX run_rule_versions_run_idx
    ON run_rule_versions (organization_id, run_id);

CREATE TABLE match_groups (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    run_id UUID NOT NULL,
    layer TEXT NOT NULL DEFAULT 'payment',
    status TEXT NOT NULL,
    rule_version INT NOT NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT match_groups_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT match_groups_run_fkey
        FOREIGN KEY (organization_id, run_id)
        REFERENCES reconciliation_runs (organization_id, id),
    CONSTRAINT match_groups_layer_check CHECK (layer IN ('payment', 'settlement', 'bank')),
    CONSTRAINT match_groups_status_check CHECK (status IN ('pending_approval', 'matched', 'partially_matched', 'exception', 'rejected')),
    CONSTRAINT match_groups_rule_version_check CHECK (rule_version > 0)
);

CREATE INDEX match_groups_run_idx
    ON match_groups (organization_id, run_id, created_at);

ALTER TABLE allocations
    ADD CONSTRAINT allocations_match_group_fkey
        FOREIGN KEY (organization_id, match_group_id)
        REFERENCES match_groups (organization_id, id);
