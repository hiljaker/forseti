CREATE TABLE expected_payments (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    merchant_order_ref TEXT,
    merchant_invoice_ref TEXT,
    merchant_expected_ref TEXT,
    expected_amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'open',
    reconciliation_status TEXT NOT NULL DEFAULT 'unmatched',
    amount_allocated_minor BIGINT NOT NULL DEFAULT 0,
    amount_unallocated_minor BIGINT NOT NULL DEFAULT 0,
    due_at TIMESTAMPTZ NOT NULL,
    version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT expected_payments_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT expected_payments_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT expected_payments_expected_amount_check CHECK (expected_amount_minor > 0),
    CONSTRAINT expected_payments_allocated_check CHECK (amount_allocated_minor >= 0),
    CONSTRAINT expected_payments_unallocated_check CHECK (amount_unallocated_minor >= 0),
    CONSTRAINT expected_payments_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT expected_payments_status_check CHECK (status IN ('open', 'partially_paid', 'paid', 'overpaid', 'void')),
    CONSTRAINT expected_payments_reconciliation_check CHECK (reconciliation_status IN ('unmatched', 'partially_matched', 'matched', 'exception')),
    CONSTRAINT expected_payments_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX expected_payments_expected_ref_key
    ON expected_payments (organization_id, merchant_expected_ref)
    WHERE merchant_expected_ref IS NOT NULL;

CREATE INDEX expected_payments_status_idx
    ON expected_payments (organization_id, status, due_at);

CREATE TABLE payment_attempts (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    expected_payment_id UUID NOT NULL,
    attempt_ref TEXT NOT NULL,
    provider_intent_ref TEXT,
    payment_method TEXT NOT NULL,
    requested_amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'initiated',
    retry_of_attempt_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT payment_attempts_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT payment_attempts_attempt_ref_key UNIQUE (organization_id, attempt_ref),
    CONSTRAINT payment_attempts_expected_payment_fkey
        FOREIGN KEY (organization_id, expected_payment_id)
        REFERENCES expected_payments (organization_id, id),
    CONSTRAINT payment_attempts_retry_fkey
        FOREIGN KEY (organization_id, retry_of_attempt_id)
        REFERENCES payment_attempts (organization_id, id),
    CONSTRAINT payment_attempts_payment_method_check CHECK (length(btrim(payment_method)) > 0),
    CONSTRAINT payment_attempts_amount_check CHECK (requested_amount_minor > 0),
    CONSTRAINT payment_attempts_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT payment_attempts_status_check CHECK (status IN ('initiated', 'pending', 'succeeded', 'failed', 'canceled', 'expired'))
);

CREATE UNIQUE INDEX payment_attempts_intent_ref_key
    ON payment_attempts (expected_payment_id, provider_intent_ref)
    WHERE provider_intent_ref IS NOT NULL;

CREATE INDEX payment_attempts_expected_payment_idx
    ON payment_attempts (organization_id, expected_payment_id, created_at DESC);

CREATE TABLE provider_transactions (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    payment_attempt_id UUID,
    provider_transaction_id TEXT NOT NULL,
    type TEXT NOT NULL DEFAULT 'payment',
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    status_raw TEXT NOT NULL,
    authorization_status TEXT NOT NULL DEFAULT 'not_required',
    capture_status TEXT NOT NULL DEFAULT 'not_captured',
    settlement_status TEXT NOT NULL DEFAULT 'not_settled',
    reconciliation_status TEXT NOT NULL DEFAULT 'unmatched',
    occurred_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ,
    parent_provider_transaction_id TEXT,
    raw_source_id UUID,
    version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT provider_transactions_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT provider_transactions_external_key UNIQUE (provider_account_id, provider_transaction_id),
    CONSTRAINT provider_transactions_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT provider_transactions_attempt_fkey
        FOREIGN KEY (organization_id, payment_attempt_id)
        REFERENCES payment_attempts (organization_id, id),
    CONSTRAINT provider_transactions_type_check CHECK (type IN ('payment')),
    CONSTRAINT provider_transactions_amount_check CHECK (amount_minor > 0),
    CONSTRAINT provider_transactions_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT provider_transactions_status_raw_check CHECK (length(btrim(status_raw)) > 0),
    CONSTRAINT provider_transactions_authorization_check CHECK (authorization_status IN ('not_required', 'pending', 'authorized', 'partially_authorized', 'failed', 'canceled', 'expired')),
    CONSTRAINT provider_transactions_capture_check CHECK (capture_status IN ('not_captured', 'pending', 'partially_captured', 'captured', 'failed', 'reversed')),
    CONSTRAINT provider_transactions_settlement_check CHECK (settlement_status IN ('not_settled', 'pending', 'settled', 'reversed')),
    CONSTRAINT provider_transactions_reconciliation_check CHECK (reconciliation_status IN ('unmatched', 'partially_matched', 'matched', 'exception')),
    CONSTRAINT provider_transactions_version_check CHECK (version > 0)
);

CREATE UNIQUE INDEX provider_transactions_attempt_key
    ON provider_transactions (payment_attempt_id)
    WHERE payment_attempt_id IS NOT NULL;

CREATE INDEX provider_transactions_occurred_idx
    ON provider_transactions (organization_id, provider_account_id, occurred_at DESC);

CREATE TABLE modifications (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    provider_transaction_id UUID NOT NULL,
    provider_modification_id TEXT NOT NULL,
    type TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    occurred_at TIMESTAMPTZ NOT NULL,
    original_reference TEXT,
    raw_source_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT modifications_external_key UNIQUE (provider_account_id, provider_modification_id),
    CONSTRAINT modifications_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT modifications_transaction_fkey
        FOREIGN KEY (organization_id, provider_transaction_id)
        REFERENCES provider_transactions (organization_id, id),
    CONSTRAINT modifications_type_check CHECK (type IN ('capture', 'refund', 'cancel', 'reversal', 'chargeback')),
    CONSTRAINT modifications_amount_check CHECK (amount_minor > 0),
    CONSTRAINT modifications_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT modifications_status_check CHECK (status IN ('pending', 'succeeded', 'failed', 'reversed'))
);

CREATE INDEX modifications_transaction_idx
    ON modifications (organization_id, provider_transaction_id, occurred_at DESC);

CREATE TABLE provider_events (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    provider_event_id TEXT,
    event_type TEXT NOT NULL,
    provider_transaction_id UUID,
    payload JSONB NOT NULL,
    signature_valid BOOLEAN NOT NULL DEFAULT false,
    occurred_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    processing_status TEXT NOT NULL DEFAULT 'received',
    delivery_count INT NOT NULL DEFAULT 1,
    dedup_key TEXT NOT NULL,
    CONSTRAINT provider_events_dedup_key_key UNIQUE (provider_account_id, dedup_key),
    CONSTRAINT provider_events_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT provider_events_transaction_fkey
        FOREIGN KEY (organization_id, provider_transaction_id)
        REFERENCES provider_transactions (organization_id, id),
    CONSTRAINT provider_events_event_type_check CHECK (length(btrim(event_type)) > 0),
    CONSTRAINT provider_events_dedup_key_check CHECK (length(btrim(dedup_key)) > 0),
    CONSTRAINT provider_events_processing_status_check CHECK (processing_status IN ('received', 'processed', 'duplicate', 'failed', 'quarantined')),
    CONSTRAINT provider_events_delivery_count_check CHECK (delivery_count >= 1)
);

CREATE UNIQUE INDEX provider_events_event_id_key
    ON provider_events (provider_account_id, provider_event_id)
    WHERE provider_event_id IS NOT NULL;

CREATE INDEX provider_events_transaction_idx
    ON provider_events (organization_id, provider_transaction_id, occurred_at DESC);

CREATE FUNCTION forbid_provider_event_mutation() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'provider_events are immutable';
    END IF;
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.organization_id IS DISTINCT FROM OLD.organization_id
        OR NEW.provider_account_id IS DISTINCT FROM OLD.provider_account_id
        OR NEW.provider_event_id IS DISTINCT FROM OLD.provider_event_id
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.provider_transaction_id IS DISTINCT FROM OLD.provider_transaction_id
        OR NEW.payload IS DISTINCT FROM OLD.payload
        OR NEW.signature_valid IS DISTINCT FROM OLD.signature_valid
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at
        OR NEW.received_at IS DISTINCT FROM OLD.received_at
        OR NEW.dedup_key IS DISTINCT FROM OLD.dedup_key
    THEN
        RAISE EXCEPTION 'provider_events identity and payload are immutable';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER provider_events_immutable_trigger
BEFORE UPDATE OR DELETE ON provider_events
FOR EACH ROW EXECUTE FUNCTION forbid_provider_event_mutation();

CREATE TABLE allocations (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    expected_payment_id UUID NOT NULL,
    provider_transaction_id UUID NOT NULL,
    match_group_id UUID,
    amount_minor BIGINT NOT NULL,
    rule_id UUID REFERENCES matching_rules (id),
    rule_version INT,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    status TEXT NOT NULL DEFAULT 'pending_approval',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT allocations_pair_key UNIQUE (expected_payment_id, provider_transaction_id),
    CONSTRAINT allocations_expected_payment_fkey
        FOREIGN KEY (organization_id, expected_payment_id)
        REFERENCES expected_payments (organization_id, id),
    CONSTRAINT allocations_transaction_fkey
        FOREIGN KEY (organization_id, provider_transaction_id)
        REFERENCES provider_transactions (organization_id, id),
    CONSTRAINT allocations_amount_check CHECK (amount_minor > 0),
    CONSTRAINT allocations_rule_pair_check CHECK ((rule_id IS NULL) = (rule_version IS NULL)),
    CONSTRAINT allocations_actor_type_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT allocations_status_check CHECK (status IN ('pending_approval', 'active', 'rejected', 'reversed'))
);

CREATE INDEX allocations_expected_payment_idx
    ON allocations (organization_id, expected_payment_id, created_at DESC);
