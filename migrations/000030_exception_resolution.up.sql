ALTER TABLE exception_cases
    ADD COLUMN resolution_reason_code TEXT,
    ADD COLUMN resolution_evidence JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE exception_cases
    ADD CONSTRAINT exception_cases_resolution_evidence_check
        CHECK (jsonb_typeof(resolution_evidence) = 'object');
