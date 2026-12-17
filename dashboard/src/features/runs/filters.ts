import type { RunListFilters } from "@/api/filters";

export type RunsQueueQuery = {
  provider_account_id?: string | undefined;
  status?: string | undefined;
  run_id?: string | undefined;
};

export const runStatusValues = ["queued", "running", "completed", "failed"] as const;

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

export function parseRunsSearchParams(
  params: Record<string, string | string[] | undefined>,
): RunsQueueQuery {
  const status = clean(firstValue(params.status))?.toLowerCase();
  return {
    provider_account_id: clean(firstValue(params.provider_account_id)),
    status: runStatusValues.find((value) => value === status),
    run_id: clean(firstValue(params.run)),
  };
}

export function buildRunsQueryString(query: RunsQueueQuery): string {
  const params = new URLSearchParams();
  if (query.provider_account_id) params.set("provider_account_id", query.provider_account_id);
  if (query.status) params.set("status", query.status);
  if (query.run_id) params.set("run", query.run_id);
  return params.toString();
}

export function runsApiFilters(query: RunsQueueQuery): RunListFilters {
  return {
    provider_account_id: query.provider_account_id,
    status: query.status,
    limit: 100,
  };
}
