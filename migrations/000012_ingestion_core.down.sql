ALTER TABLE modifications DROP CONSTRAINT modifications_raw_source_fkey;
ALTER TABLE provider_transactions DROP CONSTRAINT provider_transactions_raw_source_fkey;

DROP TABLE outbox_events;
DROP TABLE import_row_errors;
DROP TABLE import_batches;

DROP TRIGGER raw_sources_immutable_trigger ON raw_sources;
DROP FUNCTION forbid_raw_source_mutation();
DROP TABLE raw_sources;

ALTER TABLE bank_accounts DROP CONSTRAINT bank_accounts_organization_id_id_key;
