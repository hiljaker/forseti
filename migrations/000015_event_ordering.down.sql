ALTER TABLE provider_events
    DROP COLUMN processing_error;

ALTER TABLE provider_transactions
    DROP COLUMN last_event_occurred_at;
