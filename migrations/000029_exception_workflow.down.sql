DROP TABLE IF EXISTS exception_actions;

ALTER TABLE exception_cases
    DROP CONSTRAINT IF EXISTS exception_cases_organization_id_id_key;
