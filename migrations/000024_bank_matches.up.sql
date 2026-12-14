ALTER TABLE reconciliation_runs
    ADD COLUMN bank_account_id UUID,
    ADD CONSTRAINT reconciliation_runs_bank_account_fkey
        FOREIGN KEY (organization_id, bank_account_id)
        REFERENCES bank_accounts (organization_id, id),
    ADD CONSTRAINT reconciliation_runs_bank_layer_check
        CHECK (layer <> 'bank' OR bank_account_id IS NOT NULL);

CREATE TABLE bank_matches (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    bank_entry_id UUID NOT NULL,
    financial_entry_id UUID,
    payout_id UUID,
    amount_minor BIGINT NOT NULL,
    run_id UUID,
    match_group_id UUID,
    rule_id UUID,
    rule_version INT,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    status TEXT NOT NULL DEFAULT 'active',
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT bank_matches_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT bank_matches_bank_entry_fkey
        FOREIGN KEY (organization_id, bank_entry_id)
        REFERENCES bank_entries (organization_id, id),
    CONSTRAINT bank_matches_financial_entry_fkey
        FOREIGN KEY (organization_id, financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT bank_matches_run_fkey
        FOREIGN KEY (organization_id, run_id)
        REFERENCES reconciliation_runs (organization_id, id),
    CONSTRAINT bank_matches_group_fkey
        FOREIGN KEY (organization_id, match_group_id)
        REFERENCES match_groups (organization_id, id),
    CONSTRAINT bank_matches_rule_fkey
        FOREIGN KEY (organization_id, rule_id)
        REFERENCES matching_rules (organization_id, id),
    CONSTRAINT bank_matches_target_check CHECK (num_nonnulls(financial_entry_id, payout_id) = 1),
    CONSTRAINT bank_matches_amount_check CHECK (amount_minor > 0),
    CONSTRAINT bank_matches_actor_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT bank_matches_status_check CHECK (status IN ('active', 'reversed')),
    CONSTRAINT bank_matches_rule_pair_check CHECK ((rule_id IS NULL) = (rule_version IS NULL))
);

CREATE UNIQUE INDEX bank_matches_entry_financial_key
    ON bank_matches (bank_entry_id, financial_entry_id)
    WHERE financial_entry_id IS NOT NULL;

CREATE UNIQUE INDEX bank_matches_entry_payout_key
    ON bank_matches (bank_entry_id, payout_id)
    WHERE payout_id IS NOT NULL;

CREATE INDEX bank_matches_run_idx
    ON bank_matches (organization_id, run_id, created_at);
CREATE INDEX bank_matches_financial_idx
    ON bank_matches (organization_id, financial_entry_id, status);
