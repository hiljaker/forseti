ALTER TABLE provider_transactions
    ADD COLUMN raw_row_id TEXT;

CREATE INDEX provider_transactions_raw_row_idx
    ON provider_transactions (raw_source_id, raw_row_id)
    WHERE raw_row_id IS NOT NULL;
