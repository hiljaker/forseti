ALTER TABLE allocations DROP CONSTRAINT IF EXISTS allocations_match_group_fkey;
UPDATE allocations SET match_group_id = NULL WHERE match_group_id IS NOT NULL;
DROP TABLE IF EXISTS match_groups;
DROP TABLE IF EXISTS run_rule_versions;
DROP TABLE IF EXISTS reconciliation_runs;
