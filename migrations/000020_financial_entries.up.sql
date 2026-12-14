CREATE UNIQUE INDEX modifications_organization_id_id_key
    ON modifications (organization_id, id);

CREATE TABLE financial_entries (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    provider_transaction_id UUID,
    modification_id UUID,
    entry_type TEXT NOT NULL,
    direction TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    effective_date DATE NOT NULL,
    source TEXT NOT NULL,
    provenance JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'active',
    source_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT financial_entries_source_key UNIQUE (organization_id, source_key),
    CONSTRAINT financial_entries_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT financial_entries_transaction_fkey
        FOREIGN KEY (organization_id, provider_transaction_id)
        REFERENCES provider_transactions (organization_id, id),
    CONSTRAINT financial_entries_modification_fkey
        FOREIGN KEY (organization_id, modification_id)
        REFERENCES modifications (organization_id, id),
    CONSTRAINT financial_entries_type_check CHECK (entry_type IN (
        'payment_credit', 'fee_debit', 'tax_debit', 'refund_debit',
        'chargeback_debit', 'chargeback_reversal_credit', 'adjustment_debit',
        'adjustment_credit', 'reserve_hold', 'reserve_release',
        'reserve_application', 'reserve_adjustment', 'payout_debit',
        'rounding_adjustment'
    )),
    CONSTRAINT financial_entries_direction_check CHECK (direction IN ('in', 'out')),
    CONSTRAINT financial_entries_amount_check CHECK (amount_minor > 0),
    CONSTRAINT financial_entries_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT financial_entries_source_check CHECK (source IN ('provider', 'report', 'manual')),
    CONSTRAINT financial_entries_status_check CHECK (status IN ('active', 'reversed')),
    CONSTRAINT financial_entries_source_key_check CHECK (length(btrim(source_key)) > 0)
);

CREATE INDEX financial_entries_organization_idx
    ON financial_entries (organization_id, effective_date, entry_type);
CREATE INDEX financial_entries_transaction_idx
    ON financial_entries (organization_id, provider_transaction_id);
CREATE INDEX financial_entries_modification_idx
    ON financial_entries (organization_id, modification_id);
