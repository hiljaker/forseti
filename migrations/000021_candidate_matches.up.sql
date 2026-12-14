CREATE UNIQUE INDEX allocations_organization_id_id_key
    ON allocations (organization_id, id);

CREATE TABLE candidate_matches (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    run_id UUID NOT NULL,
    layer TEXT NOT NULL DEFAULT 'payment',
    left_entity_type TEXT NOT NULL,
    left_entity_id UUID NOT NULL,
    right_entity_type TEXT NOT NULL,
    right_entity_id UUID NOT NULL,
    score NUMERIC(5,2) NOT NULL,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    rule_id UUID,
    rule_version INT,
    result_match_group_id UUID,
    result_allocation_id UUID,
    status TEXT NOT NULL DEFAULT 'open',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT candidate_matches_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT candidate_matches_run_fkey
        FOREIGN KEY (organization_id, run_id)
        REFERENCES reconciliation_runs (organization_id, id),
    CONSTRAINT candidate_matches_rule_fkey
        FOREIGN KEY (organization_id, rule_id)
        REFERENCES matching_rules (organization_id, id),
    CONSTRAINT candidate_matches_result_group_fkey
        FOREIGN KEY (organization_id, result_match_group_id)
        REFERENCES match_groups (organization_id, id),
    CONSTRAINT candidate_matches_result_allocation_fkey
        FOREIGN KEY (organization_id, result_allocation_id)
        REFERENCES allocations (organization_id, id),
    CONSTRAINT candidate_matches_layer_check CHECK (layer IN ('payment', 'settlement', 'bank')),
    CONSTRAINT candidate_matches_left_type_check CHECK (left_entity_type IN ('expected_payment', 'provider_transaction', 'payout', 'bank_entry')),
    CONSTRAINT candidate_matches_right_type_check CHECK (right_entity_type IN ('expected_payment', 'provider_transaction', 'payout', 'bank_entry')),
    CONSTRAINT candidate_matches_score_check CHECK (score >= 0 AND score <= 100),
    CONSTRAINT candidate_matches_status_check CHECK (status IN ('open', 'accepted', 'rejected', 'expired')),
    CONSTRAINT candidate_matches_rule_pair_check CHECK ((rule_id IS NULL) = (rule_version IS NULL))
);

CREATE UNIQUE INDEX candidate_matches_open_pair_idx
    ON candidate_matches (
        organization_id, left_entity_type, left_entity_id,
        right_entity_type, right_entity_id
    )
    WHERE status = 'open';

CREATE INDEX candidate_matches_run_status_idx
    ON candidate_matches (organization_id, run_id, status, created_at DESC);
CREATE INDEX candidate_matches_left_idx
    ON candidate_matches (organization_id, left_entity_type, left_entity_id, status);
CREATE INDEX candidate_matches_right_idx
    ON candidate_matches (organization_id, right_entity_type, right_entity_id, status);
