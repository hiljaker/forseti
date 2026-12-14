ALTER TABLE reserve_policies
    ADD CONSTRAINT reserve_policies_organization_id_id_key UNIQUE (organization_id, id);

CREATE TABLE reserve_movements (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    reserve_policy_id UUID NOT NULL,
    movement_type TEXT NOT NULL,
    direction TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    effective_date DATE NOT NULL,
    release_eligible_at DATE,
    status TEXT NOT NULL DEFAULT 'settled',
    payout_id UUID,
    financial_entry_id UUID NOT NULL,
    source_financial_entry_id UUID,
    source_movement_id UUID,
    source_key TEXT NOT NULL,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    evidence JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reserve_movements_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT reserve_movements_source_key UNIQUE (organization_id, source_key),
    CONSTRAINT reserve_movements_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT reserve_movements_policy_fkey
        FOREIGN KEY (organization_id, reserve_policy_id)
        REFERENCES reserve_policies (organization_id, id),
    CONSTRAINT reserve_movements_entry_fkey
        FOREIGN KEY (organization_id, financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT reserve_movements_source_entry_fkey
        FOREIGN KEY (organization_id, source_financial_entry_id)
        REFERENCES financial_entries (organization_id, id),
    CONSTRAINT reserve_movements_source_movement_fkey
        FOREIGN KEY (organization_id, source_movement_id)
        REFERENCES reserve_movements (organization_id, id),
    CONSTRAINT reserve_movements_type_check CHECK (movement_type IN ('hold', 'release', 'application', 'adjustment')),
    CONSTRAINT reserve_movements_direction_check CHECK (direction IN ('in', 'out')),
    CONSTRAINT reserve_movements_status_check CHECK (status IN ('pending', 'settled', 'reversed')),
    CONSTRAINT reserve_movements_amount_check CHECK (amount_minor > 0),
    CONSTRAINT reserve_movements_currency_check CHECK (char_length(currency) = 3),
    CONSTRAINT reserve_movements_source_key_check CHECK (length(btrim(source_key)) > 0),
    CONSTRAINT reserve_movements_actor_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT reserve_movements_type_direction_check CHECK (
        (movement_type = 'hold' AND direction = 'out')
        OR (movement_type IN ('release', 'application') AND direction = 'in')
        OR (movement_type = 'adjustment')
    ),
    CONSTRAINT reserve_movements_hold_eligibility_check CHECK (
        (movement_type = 'hold' AND release_eligible_at IS NOT NULL)
        OR (movement_type <> 'hold' AND release_eligible_at IS NULL)
    ),
    CONSTRAINT reserve_movements_self_reference_check CHECK (source_movement_id IS NULL OR source_movement_id <> id)
);

CREATE UNIQUE INDEX reserve_movements_release_hold_key
    ON reserve_movements (organization_id, source_movement_id)
    WHERE movement_type = 'release' AND source_movement_id IS NOT NULL;

CREATE UNIQUE INDEX reserve_movements_application_allocation_key
    ON reserve_movements (
        organization_id,
        source_financial_entry_id,
        COALESCE(source_movement_id, '00000000-0000-0000-0000-000000000000'::uuid)
    )
    WHERE movement_type = 'application' AND source_financial_entry_id IS NOT NULL;

CREATE INDEX reserve_movements_account_idx
    ON reserve_movements (organization_id, provider_account_id, currency, effective_date);

CREATE INDEX reserve_movements_release_idx
    ON reserve_movements (organization_id, movement_type, status, release_eligible_at);

CREATE INDEX reserve_movements_source_entry_idx
    ON reserve_movements (organization_id, source_financial_entry_id);
