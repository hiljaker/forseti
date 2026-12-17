import type { ExceptionListFilters } from "@/api/filters";
import type { ExceptionSummary } from "@/api/client";

export type ExceptionSort = "newest" | "oldest" | "amount_desc" | "severity_desc";

export type ExceptionQueueQuery = {
  layer?: string | undefined;
  type?: string | undefined;
  severity?: string | undefined;
  status?: string | undefined;
  assignee_id?: string | undefined;
  cursor?: string | undefined;
  sort: ExceptionSort;
};

export const exceptionLayerValues = ["payment", "settlement", "bank"] as const;
export const exceptionSeverityValues = ["critical", "high", "medium", "low"] as const;
export const exceptionStatusValues = [
  "open",
  "assigned",
  "in_review",
  "pending_approval",
  "resolved",
  "closed",
  "reopened",
] as const;

export const exceptionSortOptions: { value: ExceptionSort; label: string }[] = [
  { value: "newest", label: "Terbaru" },
  { value: "oldest", label: "Terlama" },
  { value: "amount_desc", label: "Nominal terbesar" },
  { value: "severity_desc", label: "Severity tertinggi" },
];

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

export function parseExceptionQueueSearchParams(
  params: Record<string, string | string[] | undefined>,
): ExceptionQueueQuery {
  const rawSort = firstValue(params.sort);
  const sort = exceptionSortOptions.find((item) => item.value === rawSort)?.value ?? "newest";
  return {
    layer: clean(firstValue(params.layer))?.toLowerCase(),
    type: clean(firstValue(params.type))?.toLowerCase(),
    severity: clean(firstValue(params.severity))?.toLowerCase(),
    status: clean(firstValue(params.status))?.toLowerCase(),
    assignee_id: clean(firstValue(params.assignee_id)),
    cursor: clean(firstValue(params.cursor)),
    sort,
  };
}

export function buildExceptionQueryString(query: ExceptionQueueQuery): string {
  const params = new URLSearchParams();
  if (query.layer) params.set("layer", query.layer);
  if (query.type) params.set("type", query.type);
  if (query.severity) params.set("severity", query.severity);
  if (query.status) params.set("status", query.status);
  if (query.assignee_id) params.set("assignee_id", query.assignee_id);
  if (query.cursor) params.set("cursor", query.cursor);
  if (query.sort !== "newest") params.set("sort", query.sort);
  return params.toString();
}

export function exceptionApiFilters(
  query: ExceptionQueueQuery,
  limit = 50,
): ExceptionListFilters {
  return {
    layer: query.layer,
    type: query.type,
    severity: query.severity,
    status: query.status,
    assignee_id: query.assignee_id,
    cursor: query.cursor,
    limit,
  };
}

const severityRank: Record<string, number> = {
  critical: 4,
  high: 3,
  medium: 2,
  low: 1,
};

export function sortExceptions(
  items: readonly ExceptionSummary[],
  sort: ExceptionSort,
): ExceptionSummary[] {
  const copy = [...items];
  switch (sort) {
    case "newest":
      return copy.sort(
        (left, right) =>
          right.opened_at.localeCompare(left.opened_at) || right.id.localeCompare(left.id),
      );
    case "oldest":
      return copy.sort(
        (left, right) =>
          left.opened_at.localeCompare(right.opened_at) || left.id.localeCompare(right.id),
      );
    case "amount_desc":
      return copy.sort((left, right) => {
        const leftAmount = left.amount_minor ?? -1;
        const rightAmount = right.amount_minor ?? -1;
        return rightAmount - leftAmount || right.opened_at.localeCompare(left.opened_at);
      });
    case "severity_desc":
      return copy.sort((left, right) => {
        const rank = (severityRank[right.severity] ?? 0) - (severityRank[left.severity] ?? 0);
        return rank || right.opened_at.localeCompare(left.opened_at);
      });
  }
}
