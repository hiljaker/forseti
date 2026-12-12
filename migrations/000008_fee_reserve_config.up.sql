CREATE EXTENSION IF NOT EXISTS btree_gist;

ALTER TABLE provider_accounts
    ADD CONSTRAINT provider_accounts_organization_id_id_key UNIQUE (organization_id, id);

CREATE TABLE fee_schedules (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    version INT NOT NULL,
    percentage NUMERIC(7,4) NOT NULL,
    fixed_fee_minor BIGINT NOT NULL DEFAULT 0,
    vat_rate NUMERIC(7,4) NOT NULL DEFAULT 0,
    withholding_rate NUMERIC(7,4) NOT NULL DEFAULT 0,
    withholding_basis TEXT NOT NULL DEFAULT 'gross',
    effective_from DATE NOT NULL,
    effective_to DATE,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fee_schedules_provider_version_key UNIQUE (provider_account_id, version),
    CONSTRAINT fee_schedules_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT fee_schedules_percentage_check CHECK (percentage >= 0 AND percentage <= 1),
    CONSTRAINT fee_schedules_fixed_fee_check CHECK (fixed_fee_minor >= 0),
    CONSTRAINT fee_schedules_vat_rate_check CHECK (vat_rate >= 0 AND vat_rate <= 1),
    CONSTRAINT fee_schedules_withholding_rate_check CHECK (withholding_rate >= 0 AND withholding_rate <= 1),
    CONSTRAINT fee_schedules_withholding_basis_check CHECK (withholding_basis IN ('gross', 'fee')),
    CONSTRAINT fee_schedules_effective_range_check CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT fee_schedules_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT fee_schedules_no_overlap EXCLUDE USING gist (
        provider_account_id WITH =,
        daterange(effective_from, COALESCE(effective_to, 'infinity'::date), '[]') WITH &&
    ) WHERE (status = 'active')
);

CREATE INDEX fee_schedules_organization_idx ON fee_schedules (organization_id, provider_account_id, effective_from DESC);

CREATE TABLE reserve_policies (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    version INT NOT NULL,
    basis TEXT NOT NULL,
    rate NUMERIC(7,4) NOT NULL,
    release_delay_days INT NOT NULL,
    release_frequency TEXT NOT NULL,
    minimum_balance_minor BIGINT NOT NULL DEFAULT 0,
    allowed_negative_minor BIGINT NOT NULL DEFAULT 0,
    early_release_on_refund BOOLEAN NOT NULL DEFAULT false,
    effective_from DATE NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT reserve_policies_provider_version_key UNIQUE (provider_account_id, version),
    CONSTRAINT reserve_policies_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT reserve_policies_basis_check CHECK (basis IN ('gross', 'net')),
    CONSTRAINT reserve_policies_rate_check CHECK (rate >= 0 AND rate <= 1),
    CONSTRAINT reserve_policies_release_delay_check CHECK (release_delay_days >= 0),
    CONSTRAINT reserve_policies_release_frequency_check CHECK (release_frequency IN ('daily', 'weekly', 'monthly')),
    CONSTRAINT reserve_policies_minimum_balance_check CHECK (minimum_balance_minor >= 0),
    CONSTRAINT reserve_policies_allowed_negative_check CHECK (allowed_negative_minor >= 0),
    CONSTRAINT reserve_policies_status_check CHECK (status IN ('active', 'inactive'))
);

CREATE UNIQUE INDEX reserve_policies_one_active_idx
    ON reserve_policies (provider_account_id)
    WHERE status = 'active';

CREATE INDEX reserve_policies_organization_idx ON reserve_policies (organization_id, provider_account_id, version DESC);
