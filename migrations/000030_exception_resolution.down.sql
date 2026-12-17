ALTER TABLE exception_cases
    DROP CONSTRAINT IF EXISTS exception_cases_resolution_evidence_check,
    DROP COLUMN IF EXISTS resolution_evidence,
    DROP COLUMN IF EXISTS resolution_reason_code;
