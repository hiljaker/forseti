ALTER TABLE provider_transactions
    ADD COLUMN last_event_occurred_at TIMESTAMPTZ;

ALTER TABLE provider_events
    ADD COLUMN processing_error TEXT;
