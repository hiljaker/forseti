ALTER TABLE raw_sources
    ADD CONSTRAINT raw_sources_organization_id_id_key UNIQUE (organization_id, id);

CREATE TABLE bank_statements (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    bank_account_id UUID NOT NULL,
    statement_ref TEXT NOT NULL,
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    checksum TEXT NOT NULL,
    raw_source_id UUID NOT NULL,
    import_batch_id UUID NOT NULL,
    status TEXT NOT NULL DEFAULT 'received',
    imported_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT bank_statements_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT bank_statements_bank_account_key UNIQUE (bank_account_id, checksum),
    CONSTRAINT bank_statements_import_batch_key UNIQUE (import_batch_id),
    CONSTRAINT bank_statements_bank_fkey
        FOREIGN KEY (organization_id, bank_account_id)
        REFERENCES bank_accounts (organization_id, id),
    CONSTRAINT bank_statements_raw_source_fkey
        FOREIGN KEY (organization_id, raw_source_id)
        REFERENCES raw_sources (organization_id, id),
    CONSTRAINT bank_statements_import_batch_fkey
        FOREIGN KEY (organization_id, import_batch_id)
        REFERENCES import_batches (organization_id, id),
    CONSTRAINT bank_statements_ref_check CHECK (length(btrim(statement_ref)) > 0),
    CONSTRAINT bank_statements_period_check CHECK (period_end >= period_start),
    CONSTRAINT bank_statements_checksum_check CHECK (length(btrim(checksum)) > 0),
    CONSTRAINT bank_statements_status_check CHECK (status IN ('received', 'parsing', 'validating', 'completed', 'completed_with_errors', 'failed'))
);

CREATE INDEX bank_statements_organization_idx
    ON bank_statements (organization_id, imported_at DESC);
CREATE INDEX bank_statements_bank_account_idx
    ON bank_statements (organization_id, bank_account_id, period_start DESC);

CREATE TABLE bank_statement_entries (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    bank_statement_id UUID NOT NULL,
    row_number INT NOT NULL,
    value_date DATE,
    booking_date DATE,
    effective_date DATE NOT NULL,
    direction TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    reference TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    balance_minor BIGINT,
    row_hash TEXT NOT NULL,
    raw_source_id UUID NOT NULL,
    import_batch_id UUID NOT NULL,
    raw_row_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'unmatched',
    CONSTRAINT bank_statement_entries_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT bank_statement_entries_statement_fkey
        FOREIGN KEY (organization_id, bank_statement_id)
        REFERENCES bank_statements (organization_id, id),
    CONSTRAINT bank_statement_entries_raw_source_fkey
        FOREIGN KEY (organization_id, raw_source_id)
        REFERENCES raw_sources (organization_id, id),
    CONSTRAINT bank_statement_entries_import_batch_fkey
        FOREIGN KEY (organization_id, import_batch_id)
        REFERENCES import_batches (organization_id, id),
    CONSTRAINT bank_statement_entries_row_key UNIQUE (bank_statement_id, row_number),
    CONSTRAINT bank_statement_entries_row_hash_key UNIQUE (bank_statement_id, row_hash),
    CONSTRAINT bank_statement_entries_row_check CHECK (row_number > 0),
    CONSTRAINT bank_statement_entries_date_check CHECK (value_date IS NOT NULL OR booking_date IS NOT NULL),
    CONSTRAINT bank_statement_entries_effective_date_check CHECK (effective_date IS NOT NULL),
    CONSTRAINT bank_statement_entries_direction_check CHECK (direction IN ('in', 'out')),
    CONSTRAINT bank_statement_entries_amount_check CHECK (amount_minor > 0),
    CONSTRAINT bank_statement_entries_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT bank_statement_entries_row_hash_check CHECK (length(btrim(row_hash)) > 0),
    CONSTRAINT bank_statement_entries_raw_row_check CHECK (length(btrim(raw_row_id)) > 0),
    CONSTRAINT bank_statement_entries_status_check CHECK (status IN ('unmatched', 'matched', 'exception'))
);

CREATE INDEX bank_statement_entries_statement_idx
    ON bank_statement_entries (organization_id, bank_statement_id, row_number);
CREATE INDEX bank_statement_entries_import_idx
    ON bank_statement_entries (organization_id, import_batch_id);

CREATE TABLE bank_entries (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    bank_account_id UUID NOT NULL,
    statement_entry_id UUID,
    entry_type TEXT NOT NULL,
    direction TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    effective_date DATE NOT NULL,
    reference TEXT NOT NULL DEFAULT '',
    raw_source_id UUID,
    import_batch_id UUID,
    raw_row_id TEXT,
    provenance JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT bank_entries_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT bank_entries_statement_entry_key UNIQUE (statement_entry_id),
    CONSTRAINT bank_entries_bank_fkey
        FOREIGN KEY (organization_id, bank_account_id)
        REFERENCES bank_accounts (organization_id, id),
    CONSTRAINT bank_entries_statement_entry_fkey
        FOREIGN KEY (organization_id, statement_entry_id)
        REFERENCES bank_statement_entries (organization_id, id),
    CONSTRAINT bank_entries_raw_source_fkey
        FOREIGN KEY (organization_id, raw_source_id)
        REFERENCES raw_sources (organization_id, id),
    CONSTRAINT bank_entries_import_batch_fkey
        FOREIGN KEY (organization_id, import_batch_id)
        REFERENCES import_batches (organization_id, id),
    CONSTRAINT bank_entries_type_check CHECK (entry_type IN ('bank_credit', 'bank_fee_debit', 'bank_adjustment_debit', 'bank_adjustment_credit', 'bank_return_debit')),
    CONSTRAINT bank_entries_direction_check CHECK (direction IN ('in', 'out')),
    CONSTRAINT bank_entries_amount_check CHECK (amount_minor > 0),
    CONSTRAINT bank_entries_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT bank_entries_status_check CHECK (status IN ('active', 'reversed')),
    CONSTRAINT bank_entries_provenance_check CHECK (jsonb_typeof(provenance) = 'object')
);

CREATE INDEX bank_entries_organization_idx
    ON bank_entries (organization_id, effective_date DESC);
CREATE INDEX bank_entries_bank_account_idx
    ON bank_entries (organization_id, bank_account_id, effective_date DESC);
CREATE INDEX bank_entries_import_idx
    ON bank_entries (organization_id, import_batch_id)
    WHERE import_batch_id IS NOT NULL;
