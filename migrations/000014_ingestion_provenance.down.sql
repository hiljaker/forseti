DROP INDEX provider_transactions_raw_row_idx;

ALTER TABLE provider_transactions
    DROP COLUMN raw_row_id;
