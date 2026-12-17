ALTER TABLE exception_cases
    ADD CONSTRAINT exception_cases_organization_id_id_key UNIQUE (organization_id, id);

CREATE TABLE exception_actions (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    exception_id UUID NOT NULL,
    action TEXT NOT NULL,
    actor_type TEXT NOT NULL,
    actor_id UUID,
    note TEXT NOT NULL DEFAULT '',
    before JSONB NOT NULL DEFAULT '{}'::jsonb,
    after JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT exception_actions_organization_id_id_key UNIQUE (organization_id, id),
    CONSTRAINT exception_actions_exception_fkey
        FOREIGN KEY (organization_id, exception_id)
        REFERENCES exception_cases (organization_id, id),
    CONSTRAINT exception_actions_action_check CHECK (length(btrim(action)) > 0),
    CONSTRAINT exception_actions_actor_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT exception_actions_actor_id_check CHECK (actor_type <> 'user' OR actor_id IS NOT NULL),
    CONSTRAINT exception_actions_before_check CHECK (jsonb_typeof(before) = 'object'),
    CONSTRAINT exception_actions_after_check CHECK (jsonb_typeof(after) = 'object')
);

CREATE INDEX exception_actions_exception_idx
    ON exception_actions (organization_id, exception_id, created_at, id);
