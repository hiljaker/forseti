CREATE TABLE payouts (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    bank_account_id UUID NOT NULL,
    settlement_batch_id UUID,
    financial_entry_id UUID NOT NULL,
    payout_ref TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    carry_forward_minor BIGINT NOT NULL DEFAULT 0,
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'expected',
    allocation_status TEXT NOT NULL DEFAULT 'unallocated',
    paid_at TIMESTAMPTZ,
    allocated_amount_minor BIGINT NOT NULL DEFAULT 0,
    unallocated_amount_minor BIGINT NOT NULL,
    raw_source_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payouts_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT payouts_provider_ref_key UNIQUE (provider_account_id, payout_ref),
    CONSTRAINT payouts_financial_entry_key UNIQUE (financial_entry_id),
    CONSTRAINT payouts_settlement_batch_key UNIQUE (organization_id, settlement_batch_id),
    CONSTRAINT payouts_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT payouts_bank_fkey
        FOREIGN KEY (organization_id, bank_account_id)
        REFERENCES bank_accounts (organization_id, id),
    CONSTRAINT payouts_batch_fkey
        FOREIGN KEY (organization_id, settlement_batch_id)
        REFERENCES settlement_batches (organization_id, id),
    CONSTRAINT payouts_entry_fkey
        FOREIGN KEY (organization_id, financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT payouts_raw_source_fkey
        FOREIGN KEY (organization_id, raw_source_id)
        REFERENCES raw_sources (organization_id, id),
    CONSTRAINT payouts_ref_check CHECK (length(btrim(payout_ref)) > 0),
    CONSTRAINT payouts_amount_check CHECK (amount_minor > 0),
    CONSTRAINT payouts_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT payouts_status_check CHECK (status IN (
        'expected', 'initiated', 'paid_out', 'awaiting_bank_credit',
        'bank_credited', 'returned', 'mismatch'
    )),
    CONSTRAINT payouts_allocation_status_check CHECK (allocation_status IN (
        'unallocated', 'partially_allocated', 'allocated'
    )),
    CONSTRAINT payouts_allocation_totals_check CHECK (
        allocated_amount_minor >= 0
        AND unallocated_amount_minor >= 0
        AND allocated_amount_minor + unallocated_amount_minor = amount_minor
    ),
    CONSTRAINT payouts_paid_at_check CHECK (
        (status = 'expected' AND paid_at IS NULL)
        OR status <> 'expected'
    )
);

CREATE INDEX payouts_organization_idx
    ON payouts (organization_id, status, created_at DESC);
CREATE INDEX payouts_provider_idx
    ON payouts (organization_id, provider_account_id, currency, created_at DESC);
CREATE INDEX payouts_bank_idx
    ON payouts (organization_id, bank_account_id, created_at DESC);

ALTER TABLE reserve_movements
    ADD CONSTRAINT reserve_movements_payout_fkey
        FOREIGN KEY (organization_id, payout_id)
        REFERENCES payouts (organization_id, id);

CREATE INDEX reserve_movements_payout_idx
    ON reserve_movements (organization_id, payout_id);

ALTER TABLE bank_matches
    ADD CONSTRAINT bank_matches_payout_fkey
        FOREIGN KEY (organization_id, payout_id)
        REFERENCES payouts (organization_id, id);

CREATE INDEX bank_matches_payout_idx
    ON bank_matches (organization_id, payout_id, status);
