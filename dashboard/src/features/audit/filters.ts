import type { AuditListFilters } from "@/api/filters";

export type AuditQueueQuery = {
  entity_type?: string | undefined;
  entity_id?: string | undefined;
  actor_id?: string | undefined;
  action?: string | undefined;
  from?: string | undefined;
  to?: string | undefined;
  cursor?: string | undefined;
};

function firstValue(value: string | string[] | undefined): string | undefined {
  if (Array.isArray(value)) {
    return value[0];
  }
  return value;
}

function clean(value: string | undefined): string | undefined {
  const trimmed = value?.trim();
  return trimmed ? trimmed : undefined;
}

export function parseAuditSearchParams(
  params: Record<string, string | string[] | undefined>,
): AuditQueueQuery {
  return {
    entity_type: clean(firstValue(params.entity_type)),
    entity_id: clean(firstValue(params.entity_id)),
    actor_id: clean(firstValue(params.actor_id)),
    action: clean(firstValue(params.action)),
    from: clean(firstValue(params.from)),
    to: clean(firstValue(params.to)),
    cursor: clean(firstValue(params.cursor)),
  };
}

export function buildAuditQueryString(query: AuditQueueQuery): string {
  const params = new URLSearchParams();
  if (query.entity_type) params.set("entity_type", query.entity_type);
  if (query.entity_id) params.set("entity_id", query.entity_id);
  if (query.actor_id) params.set("actor_id", query.actor_id);
  if (query.action) params.set("action", query.action);
  if (query.from) params.set("from", query.from);
  if (query.to) params.set("to", query.to);
  if (query.cursor) params.set("cursor", query.cursor);
  return params.toString();
}

export function hasAuditFilters(query: AuditQueueQuery): boolean {
  return Boolean(
    query.entity_type ||
      query.entity_id ||
      query.actor_id ||
      query.action ||
      query.from ||
      query.to,
  );
}

export function auditApiFilters(query: AuditQueueQuery): AuditListFilters {
  return {
    entity_type: query.entity_type,
    entity_id: query.entity_id,
    actor_id: query.actor_id,
    action: query.action,
    from: query.from,
    to: query.to,
    cursor: query.cursor,
    limit: 50,
  };
}
