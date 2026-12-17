CREATE TABLE payout_allocations (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    payout_id UUID NOT NULL,
    provider_transaction_id UUID,
    settlement_batch_id UUID,
    amount_minor BIGINT NOT NULL,
    run_id UUID,
    match_group_id UUID,
    rule_id UUID,
    rule_version INT,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payout_allocations_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT payout_allocations_payout_fkey
        FOREIGN KEY (organization_id, payout_id)
        REFERENCES payouts (organization_id, id),
    CONSTRAINT payout_allocations_transaction_fkey
        FOREIGN KEY (organization_id, provider_transaction_id)
        REFERENCES provider_transactions (organization_id, id),
    CONSTRAINT payout_allocations_batch_fkey
        FOREIGN KEY (organization_id, settlement_batch_id)
        REFERENCES settlement_batches (organization_id, id),
    CONSTRAINT payout_allocations_run_fkey
        FOREIGN KEY (organization_id, run_id)
        REFERENCES reconciliation_runs (organization_id, id),
    CONSTRAINT payout_allocations_group_fkey
        FOREIGN KEY (organization_id, match_group_id)
        REFERENCES match_groups (organization_id, id),
    CONSTRAINT payout_allocations_rule_fkey
        FOREIGN KEY (organization_id, rule_id)
        REFERENCES matching_rules (organization_id, id),
    CONSTRAINT payout_allocations_target_check CHECK (num_nonnulls(provider_transaction_id, settlement_batch_id) = 1),
    CONSTRAINT payout_allocations_amount_check CHECK (amount_minor > 0),
    CONSTRAINT payout_allocations_status_check CHECK (status IN ('active', 'reversed')),
    CONSTRAINT payout_allocations_actor_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT payout_allocations_rule_pair_check CHECK ((rule_id IS NULL) = (rule_version IS NULL))
);

CREATE INDEX payout_allocations_payout_idx
    ON payout_allocations (organization_id, payout_id, status);
CREATE INDEX payout_allocations_transaction_idx
    ON payout_allocations (organization_id, provider_transaction_id, status);
CREATE INDEX payout_allocations_batch_idx
    ON payout_allocations (organization_id, settlement_batch_id, status);
