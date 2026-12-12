DROP TABLE allocations;

DROP TRIGGER provider_events_immutable_trigger ON provider_events;
DROP FUNCTION forbid_provider_event_mutation();
DROP TABLE provider_events;

DROP TABLE modifications;
DROP TABLE provider_transactions;
DROP TABLE payment_attempts;
DROP TABLE expected_payments;
