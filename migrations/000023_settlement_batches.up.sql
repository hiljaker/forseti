CREATE UNIQUE INDEX financial_entries_organization_id_id_key
    ON financial_entries (organization_id, id);

CREATE TABLE settlement_batches (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    batch_ref TEXT,
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    currency CHAR(3) NOT NULL,
    gross_minor BIGINT NOT NULL,
    fee_minor BIGINT NOT NULL,
    tax_minor BIGINT NOT NULL,
    net_minor BIGINT NOT NULL,
    carry_forward_minor BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'open',
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT settlement_batches_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT settlement_batches_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT settlement_batches_period_check CHECK (period_end >= period_start),
    CONSTRAINT settlement_batches_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT settlement_batches_gross_check CHECK (gross_minor >= 0),
    CONSTRAINT settlement_batches_fee_check CHECK (fee_minor >= 0),
    CONSTRAINT settlement_batches_tax_check CHECK (tax_minor >= 0),
    CONSTRAINT settlement_batches_status_check CHECK (status IN ('open', 'settled', 'reversed'))
);

CREATE UNIQUE INDEX settlement_batches_ref_key
    ON settlement_batches (provider_account_id, batch_ref)
    WHERE batch_ref IS NOT NULL AND btrim(batch_ref) <> '';

CREATE INDEX settlement_batches_provider_idx
    ON settlement_batches (organization_id, provider_account_id, period_start, period_end);

CREATE TABLE settlement_lines (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    settlement_batch_id UUID NOT NULL,
    financial_entry_id UUID NOT NULL,
    amount_minor BIGINT NOT NULL,
    type TEXT NOT NULL,
    direction TEXT NOT NULL DEFAULT 'in',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT settlement_lines_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT settlement_lines_batch_fkey
        FOREIGN KEY (organization_id, settlement_batch_id)
        REFERENCES settlement_batches (organization_id, id),
    CONSTRAINT settlement_lines_entry_fkey
        FOREIGN KEY (organization_id, financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT settlement_lines_amount_check CHECK (amount_minor > 0),
    CONSTRAINT settlement_lines_direction_check CHECK (direction IN ('in', 'out')),
    CONSTRAINT settlement_lines_type_check CHECK (type IN ('payment_credit', 'fee_debit', 'tax_debit', 'adjustment', 'rounding_adjustment'))
);

CREATE UNIQUE INDEX settlement_lines_entry_type_key
    ON settlement_lines (settlement_batch_id, financial_entry_id, type);

CREATE INDEX settlement_lines_batch_idx
    ON settlement_lines (organization_id, settlement_batch_id);
