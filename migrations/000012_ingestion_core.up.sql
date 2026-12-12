ALTER TABLE bank_accounts
    ADD CONSTRAINT bank_accounts_organization_id_id_key UNIQUE (organization_id, id);

CREATE TABLE raw_sources (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    source_type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    storage_uri TEXT NOT NULL,
    checksum TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    content_type TEXT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT raw_sources_source_type_check CHECK (source_type IN ('file', 'webhook', 'api')),
    CONSTRAINT raw_sources_source_id_check CHECK (length(btrim(source_id)) > 0),
    CONSTRAINT raw_sources_storage_uri_check CHECK (length(btrim(storage_uri)) > 0),
    CONSTRAINT raw_sources_checksum_check CHECK (length(btrim(checksum)) > 0),
    CONSTRAINT raw_sources_size_check CHECK (size_bytes >= 0),
    CONSTRAINT raw_sources_content_type_check CHECK (length(btrim(content_type)) > 0)
);

CREATE INDEX raw_sources_organization_idx ON raw_sources (organization_id, received_at DESC);

CREATE FUNCTION forbid_raw_source_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'raw_sources are immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER raw_sources_immutable_trigger
BEFORE UPDATE OR DELETE ON raw_sources
FOR EACH ROW EXECUTE FUNCTION forbid_raw_source_mutation();

CREATE TABLE import_batches (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    source_type TEXT NOT NULL,
    provider_account_id UUID,
    bank_account_id UUID,
    filename TEXT NOT NULL,
    checksum TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'received',
    total_rows INT NOT NULL DEFAULT 0,
    valid_rows INT NOT NULL DEFAULT 0,
    invalid_rows INT NOT NULL DEFAULT 0,
    supersedes_import_id UUID,
    raw_source_id UUID NOT NULL REFERENCES raw_sources (id),
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT import_batches_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT import_batches_checksum_key UNIQUE (organization_id, source_type, checksum),
    CONSTRAINT import_batches_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT import_batches_bank_fkey
        FOREIGN KEY (organization_id, bank_account_id)
        REFERENCES bank_accounts (organization_id, id),
    CONSTRAINT import_batches_supersedes_fkey
        FOREIGN KEY (organization_id, supersedes_import_id)
        REFERENCES import_batches (organization_id, id),
    CONSTRAINT import_batches_source_type_check CHECK (source_type IN ('provider_report', 'bank_statement', 'expected_payment')),
    CONSTRAINT import_batches_status_check CHECK (status IN ('received', 'parsing', 'validating', 'completed', 'completed_with_errors', 'failed')),
    CONSTRAINT import_batches_filename_check CHECK (length(btrim(filename)) > 0),
    CONSTRAINT import_batches_checksum_check CHECK (length(btrim(checksum)) > 0),
    CONSTRAINT import_batches_rows_check CHECK (total_rows >= 0 AND valid_rows >= 0 AND invalid_rows >= 0)
);

CREATE INDEX import_batches_organization_idx ON import_batches (organization_id, received_at DESC);
CREATE INDEX import_batches_status_idx ON import_batches (status, received_at);

CREATE TABLE import_row_errors (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    import_batch_id UUID NOT NULL,
    row_number INT NOT NULL,
    field TEXT NOT NULL DEFAULT '',
    raw_value TEXT NOT NULL DEFAULT '',
    error_code TEXT NOT NULL,
    error_message TEXT NOT NULL,
    row_hash TEXT NOT NULL DEFAULT '',
    CONSTRAINT import_row_errors_batch_fkey
        FOREIGN KEY (organization_id, import_batch_id)
        REFERENCES import_batches (organization_id, id),
    CONSTRAINT import_row_errors_row_check CHECK (row_number >= 0),
    CONSTRAINT import_row_errors_code_check CHECK (length(btrim(error_code)) > 0),
    CONSTRAINT import_row_errors_message_check CHECK (length(btrim(error_message)) > 0),
    CONSTRAINT import_row_errors_unique UNIQUE (import_batch_id, row_number, field, error_code)
);

CREATE INDEX import_row_errors_batch_idx ON import_row_errors (import_batch_id, row_number);

CREATE TABLE outbox_events (
    id UUID PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ,
    retry_count INT NOT NULL DEFAULT 0,
    CONSTRAINT outbox_events_aggregate_type_check CHECK (length(btrim(aggregate_type)) > 0),
    CONSTRAINT outbox_events_event_type_check CHECK (length(btrim(event_type)) > 0),
    CONSTRAINT outbox_events_status_check CHECK (status IN ('pending', 'published', 'failed')),
    CONSTRAINT outbox_events_retry_check CHECK (retry_count >= 0)
);

CREATE INDEX outbox_events_pending_idx ON outbox_events (status, created_at);

ALTER TABLE provider_transactions
    ADD CONSTRAINT provider_transactions_raw_source_fkey
    FOREIGN KEY (raw_source_id) REFERENCES raw_sources (id);

ALTER TABLE modifications
    ADD CONSTRAINT modifications_raw_source_fkey
    FOREIGN KEY (raw_source_id) REFERENCES raw_sources (id);
