DROP TABLE IF EXISTS run_inputs;

DROP INDEX IF EXISTS reconciliation_runs_scope_number_key;

ALTER TABLE reconciliation_runs
    DROP COLUMN IF EXISTS input_snapshot_hash,
    DROP COLUMN IF EXISTS run_number;
