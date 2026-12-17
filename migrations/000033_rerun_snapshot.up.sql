ALTER TABLE reconciliation_runs
    ADD COLUMN run_number INT NOT NULL DEFAULT 1,
    ADD COLUMN input_snapshot_hash TEXT NOT NULL DEFAULT '';

WITH numbered AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY organization_id, provider_account_id, layer,
                            COALESCE(period_id, '00000000-0000-0000-0000-000000000000'::uuid)
               ORDER BY created_at, id
           ) AS rn
    FROM reconciliation_runs
)
UPDATE reconciliation_runs rr
SET run_number = numbered.rn
FROM numbered
WHERE rr.id = numbered.id;

CREATE UNIQUE INDEX reconciliation_runs_scope_number_key
    ON reconciliation_runs (
        organization_id,
        provider_account_id,
        layer,
        COALESCE(period_id, '00000000-0000-0000-0000-000000000000'::uuid),
        run_number
    );

CREATE TABLE run_inputs (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    run_id UUID NOT NULL,
    source_type TEXT NOT NULL,
    source_id UUID NOT NULL,
    checksum TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT run_inputs_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT run_inputs_run_source_key UNIQUE (organization_id, run_id, source_type, source_id),
    CONSTRAINT run_inputs_run_fkey
        FOREIGN KEY (organization_id, run_id)
        REFERENCES reconciliation_runs (organization_id, id),
    CONSTRAINT run_inputs_source_type_check CHECK (source_type IN (
        'expected_payment', 'provider_transaction', 'bank_entry', 'financial_entry',
        'payout', 'bank_statement_entry', 'import_batch', 'provider_event', 'raw_source', 'other'
    )),
    CONSTRAINT run_inputs_checksum_check CHECK (length(btrim(checksum)) > 0)
);

CREATE INDEX run_inputs_run_idx
    ON run_inputs (organization_id, run_id, source_type, source_id);
