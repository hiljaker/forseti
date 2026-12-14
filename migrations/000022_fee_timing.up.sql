ALTER TABLE fee_schedules
    ADD COLUMN fee_timing TEXT NOT NULL DEFAULT 'at_settlement',
    ADD COLUMN fee_tolerance_minor BIGINT NOT NULL DEFAULT 0;

ALTER TABLE fee_schedules
    ADD CONSTRAINT fee_schedules_fee_timing_check CHECK (fee_timing IN ('at_settlement', 'at_payout')),
    ADD CONSTRAINT fee_schedules_fee_tolerance_check CHECK (fee_tolerance_minor >= 0);
