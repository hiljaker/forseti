CREATE TABLE expected_windows (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    provider_account_id UUID NOT NULL,
    payment_method TEXT NOT NULL,
    version INT NOT NULL,
    window_days INT NOT NULL,
    effective_from DATE NOT NULL,
    effective_to DATE,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT expected_windows_provider_method_version_key UNIQUE (provider_account_id, payment_method, version),
    CONSTRAINT expected_windows_provider_fkey
        FOREIGN KEY (organization_id, provider_account_id)
        REFERENCES provider_accounts (organization_id, id),
    CONSTRAINT expected_windows_payment_method_check CHECK (length(btrim(payment_method)) > 0),
    CONSTRAINT expected_windows_window_days_check CHECK (window_days >= 0),
    CONSTRAINT expected_windows_effective_range_check CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CONSTRAINT expected_windows_status_check CHECK (status IN ('active', 'inactive'))
);

CREATE UNIQUE INDEX expected_windows_one_active_idx
    ON expected_windows (provider_account_id, payment_method)
    WHERE status = 'active';

CREATE INDEX expected_windows_organization_idx
    ON expected_windows (organization_id, provider_account_id, payment_method, version DESC);

CREATE TABLE matching_rules (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    layer TEXT NOT NULL,
    name TEXT NOT NULL,
    priority INT NOT NULL,
    version INT NOT NULL,
    conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    match_type TEXT NOT NULL,
    tolerance_minor BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT matching_rules_name_version_key UNIQUE (organization_id, layer, name, version),
    CONSTRAINT matching_rules_layer_check CHECK (layer IN ('payment', 'settlement', 'bank')),
    CONSTRAINT matching_rules_name_check CHECK (length(btrim(name)) > 0),
    CONSTRAINT matching_rules_priority_check CHECK (priority > 0),
    CONSTRAINT matching_rules_match_type_check CHECK (match_type IN ('exact', 'group', 'candidate')),
    CONSTRAINT matching_rules_tolerance_check CHECK (tolerance_minor >= 0),
    CONSTRAINT matching_rules_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT matching_rules_conditions_array_check CHECK (jsonb_typeof(conditions) = 'array')
);

CREATE UNIQUE INDEX matching_rules_one_active_priority_idx
    ON matching_rules (organization_id, layer, priority)
    WHERE status = 'active';

CREATE INDEX matching_rules_organization_idx
    ON matching_rules (organization_id, layer, status, priority, version DESC);
