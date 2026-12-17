CREATE TABLE payout_carry_forwards (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    currency CHAR(3) NOT NULL,
    amount_minor BIGINT NOT NULL,
    source_type TEXT NOT NULL,
    source_ref TEXT NOT NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payout_carry_forwards_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT payout_carry_forwards_source_key UNIQUE (organization_id, provider_account_id, currency, source_type, source_ref),
    CONSTRAINT payout_carry_forwards_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT payout_carry_forwards_amount_check CHECK (amount_minor <> 0),
    CONSTRAINT payout_carry_forwards_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT payout_carry_forwards_source_type_check CHECK (source_type IN (
        'settlement_batch', 'payout_request', 'payout_return', 'payout', 'manual'
    )),
    CONSTRAINT payout_carry_forwards_source_ref_check CHECK (length(btrim(source_ref)) > 0),
    CONSTRAINT payout_carry_forwards_actor_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT payout_carry_forwards_evidence_check CHECK (jsonb_typeof(evidence) = 'object')
);

CREATE INDEX payout_carry_forwards_account_idx
    ON payout_carry_forwards (organization_id, provider_account_id, currency, created_at);

CREATE TABLE payout_returns (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    payout_id UUID NOT NULL,
    bank_entry_id UUID NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    effective_date DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payout_returns_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT payout_returns_bank_entry_key UNIQUE (organization_id, bank_entry_id),
    CONSTRAINT payout_returns_payout_fkey
        FOREIGN KEY (organization_id, payout_id)
        REFERENCES payouts (organization_id, id),
    CONSTRAINT payout_returns_bank_entry_fkey
        FOREIGN KEY (organization_id, bank_entry_id)
        REFERENCES bank_entries (organization_id, id),
    CONSTRAINT payout_returns_amount_check CHECK (amount_minor > 0),
    CONSTRAINT payout_returns_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT payout_returns_status_check CHECK (status IN ('active', 'reversed')),
    CONSTRAINT payout_returns_actor_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT payout_returns_evidence_check CHECK (jsonb_typeof(evidence) = 'object')
);

CREATE INDEX payout_returns_payout_idx
    ON payout_returns (organization_id, payout_id, status);
