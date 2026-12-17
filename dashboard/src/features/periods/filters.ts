import type { PeriodListFilters } from "@/api/filters";

export type PeriodsQueueQuery = {
  status?: string | undefined;
};

export const periodStatusValues = [
  "open",
  "closing",
  "closed",
  "pending_reopen",
  "reopened",
] as const;

function firstValue(value: string | string[] | undefined): string | undefined {
  if (Array.isArray(value)) {
    return value[0];
  }
  return value;
}

export function parsePeriodsSearchParams(
  params: Record<string, string | string[] | undefined>,
): PeriodsQueueQuery {
  const status = firstValue(params.status)?.trim().toLowerCase();
  return {
    status: periodStatusValues.find((value) => value === status),
  };
}

export function buildPeriodsQueryString(query: PeriodsQueueQuery): string {
  const params = new URLSearchParams();
  if (query.status) params.set("status", query.status);
  return params.toString();
}

export function periodsApiFilters(query: PeriodsQueueQuery): PeriodListFilters {
  return {
    status: query.status,
    limit: 200,
  };
}
