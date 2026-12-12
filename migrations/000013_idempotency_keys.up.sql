CREATE TABLE idempotency_keys (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    response_status INT NOT NULL DEFAULT 0,
    response_body JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT idempotency_keys_key_unique UNIQUE (organization_id, key),
    CONSTRAINT idempotency_keys_key_check CHECK (length(btrim(key)) > 0),
    CONSTRAINT idempotency_keys_request_hash_check CHECK (length(btrim(request_hash)) > 0),
    CONSTRAINT idempotency_keys_response_status_check CHECK (response_status >= 0 AND response_status <= 599)
);

CREATE INDEX idempotency_keys_expires_idx ON idempotency_keys (expires_at);
