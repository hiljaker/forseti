DROP INDEX IF EXISTS bank_matches_payout_idx;
ALTER TABLE bank_matches
    DROP CONSTRAINT IF EXISTS bank_matches_payout_fkey;

DROP INDEX IF EXISTS reserve_movements_payout_idx;
ALTER TABLE reserve_movements
    DROP CONSTRAINT IF EXISTS reserve_movements_payout_fkey;

DROP TABLE IF EXISTS payouts;
