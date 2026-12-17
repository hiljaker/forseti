CREATE TABLE prior_period_adjustments (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    original_period_id UUID NOT NULL,
    target_period_id UUID NOT NULL,
    original_financial_entry_id UUID NOT NULL,
    financial_entry_id UUID NOT NULL,
    provider_account_id UUID NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    direction TEXT NOT NULL,
    reason TEXT NOT NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT prior_period_adjustments_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT prior_period_adjustments_entry_key UNIQUE (organization_id, financial_entry_id),
    CONSTRAINT prior_period_adjustments_original_period_fkey
        FOREIGN KEY (organization_id, original_period_id)
        REFERENCES periods (organization_id, id),
    CONSTRAINT prior_period_adjustments_target_period_fkey
        FOREIGN KEY (organization_id, target_period_id)
        REFERENCES periods (organization_id, id),
    CONSTRAINT prior_period_adjustments_original_entry_fkey
        FOREIGN KEY (organization_id, original_financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT prior_period_adjustments_entry_fkey
        FOREIGN KEY (organization_id, financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT prior_period_adjustments_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT prior_period_adjustments_amount_check CHECK (amount_minor > 0),
    CONSTRAINT prior_period_adjustments_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT prior_period_adjustments_direction_check CHECK (direction IN ('in', 'out')),
    CONSTRAINT prior_period_adjustments_reason_check CHECK (length(btrim(reason)) > 0),
    CONSTRAINT prior_period_adjustments_evidence_check CHECK (jsonb_typeof(evidence) = 'object')
);

CREATE INDEX prior_period_adjustments_target_idx
    ON prior_period_adjustments (organization_id, target_period_id, created_at DESC, id DESC);
CREATE INDEX prior_period_adjustments_original_idx
    ON prior_period_adjustments (organization_id, original_period_id, created_at DESC, id DESC);
