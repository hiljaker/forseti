ALTER TABLE fee_schedules
    DROP CONSTRAINT IF EXISTS fee_schedules_fee_tolerance_check,
    DROP CONSTRAINT IF EXISTS fee_schedules_fee_timing_check,
    DROP COLUMN IF EXISTS fee_tolerance_minor,
    DROP COLUMN IF EXISTS fee_timing;
