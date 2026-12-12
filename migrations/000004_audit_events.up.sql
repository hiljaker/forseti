CREATE TABLE audit_events (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations (id),
    actor_type TEXT NOT NULL,
    actor_id UUID,
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id UUID NOT NULL,
    "before" JSONB,
    "after" JSONB,
    reason TEXT,
    request_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT audit_events_actor_type_check CHECK (actor_type IN ('user', 'system')),
    CONSTRAINT audit_events_action_check CHECK (length(btrim(action)) > 0),
    CONSTRAINT audit_events_entity_type_check CHECK (length(btrim(entity_type)) > 0)
);

CREATE INDEX audit_events_org_created_idx ON audit_events (organization_id, created_at DESC);
CREATE INDEX audit_events_entity_idx ON audit_events (organization_id, entity_type, entity_id, created_at);
