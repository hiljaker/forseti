DROP TABLE IF EXISTS bank_entries;
DROP TABLE IF EXISTS bank_statement_entries;
DROP TABLE IF EXISTS bank_statements;

ALTER TABLE raw_sources
    DROP CONSTRAINT IF EXISTS raw_sources_organization_id_id_key;
