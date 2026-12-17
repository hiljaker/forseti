import type { ImportListFilters } from "@/api/filters";

export type IngestionQueueQuery = {
  status?: string | undefined;
  source_type?: string | undefined;
  import_id?: string | undefined;
};

export const ingestionStatusValues = [
  "received",
  "parsing",
  "validating",
  "completed",
  "completed_with_errors",
  "failed",
] as const;

export const ingestionSourceValues = [
  "provider_report",
  "bank_statement",
  "expected_payment",
] as const;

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

export function parseIngestionSearchParams(
  params: Record<string, string | string[] | undefined>,
): IngestionQueueQuery {
  const status = clean(firstValue(params.status))?.toLowerCase();
  const sourceType = clean(firstValue(params.source_type))?.toLowerCase();
  const importId = clean(firstValue(params.import));
  return {
    status: ingestionStatusValues.find((value) => value === status),
    source_type: ingestionSourceValues.find((value) => value === sourceType),
    import_id: importId,
  };
}

export function buildIngestionQueryString(query: IngestionQueueQuery): string {
  const params = new URLSearchParams();
  if (query.status) params.set("status", query.status);
  if (query.source_type) params.set("source_type", query.source_type);
  if (query.import_id) params.set("import", query.import_id);
  return params.toString();
}

export function ingestionApiFilters(query: IngestionQueueQuery): ImportListFilters {
  return {
    status: query.status,
    source_type: query.source_type,
  };
}
