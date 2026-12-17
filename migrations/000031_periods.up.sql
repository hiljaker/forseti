CREATE TABLE periods (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'GMT+7',
    status TEXT NOT NULL DEFAULT 'open',
    closed_at TIMESTAMPTZ,
    closed_by UUID,
    reopened_at TIMESTAMPTZ,
    reopened_by UUID,
    version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT periods_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT periods_organization_range_key UNIQUE (organization_id, start_date, end_date),
    CONSTRAINT periods_range_check CHECK (end_date >= start_date),
    CONSTRAINT periods_status_check CHECK (status IN ('open', 'closing', 'closed', 'pending_reopen', 'reopened')),
    CONSTRAINT periods_timezone_check CHECK (length(btrim(timezone)) > 0),
    CONSTRAINT periods_version_check CHECK (version >= 1),
    CONSTRAINT periods_no_overlap EXCLUDE USING gist (
        organization_id WITH =,
        daterange(start_date, end_date, '[]') WITH &&
    )
);

CREATE INDEX periods_organization_start_idx
    ON periods (organization_id, start_date DESC, id DESC);
