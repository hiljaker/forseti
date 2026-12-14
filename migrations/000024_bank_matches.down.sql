DROP TABLE IF EXISTS bank_matches;
ALTER TABLE reconciliation_runs
    DROP CONSTRAINT IF EXISTS reconciliation_runs_bank_layer_check,
    DROP CONSTRAINT IF EXISTS reconciliation_runs_bank_account_fkey,
    DROP COLUMN IF EXISTS bank_account_id;
