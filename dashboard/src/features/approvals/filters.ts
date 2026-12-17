import type { ApprovalListFilters } from "@/api/filters";

export type ApprovalStatusFilter = "pending" | "approved" | "rejected" | "all";
export type ApprovalEntityFilter = "exception" | "manual_match" | "period_reopen";

export type ApprovalQueueQuery = {
  entity_type?: ApprovalEntityFilter | undefined;
  status: ApprovalStatusFilter;
};

export const approvalStatusFilters: { value: ApprovalStatusFilter; label: string }[] = [
  { value: "pending", label: "Pending" },
  { value: "approved", label: "Approved" },
  { value: "rejected", label: "Rejected" },
  { value: "all", label: "Semua status" },
];

export const approvalEntityFilters: { value: ApprovalEntityFilter; label: string }[] = [
  { value: "exception", label: "Exception" },
  { value: "manual_match", label: "Manual match" },
  { value: "period_reopen", label: "Period reopen" },
];

function firstValue(value: string | string[] | undefined): string | undefined {
  if (Array.isArray(value)) {
    return value[0];
  }
  return value;
}

export function parseApprovalSearchParams(
  params: Record<string, string | string[] | undefined>,
): ApprovalQueueQuery {
  const rawStatus = firstValue(params.status)?.trim().toLowerCase();
  const status =
    approvalStatusFilters.find((item) => item.value === rawStatus)?.value ?? "pending";
  const rawEntity = firstValue(params.entity_type)?.trim().toLowerCase();
  const entityType = approvalEntityFilters.find((item) => item.value === rawEntity)?.value;
  return {
    ...(entityType ? { entity_type: entityType } : {}),
    status,
  };
}

export function buildApprovalQueryString(query: ApprovalQueueQuery): string {
  const params = new URLSearchParams();
  if (query.entity_type) params.set("entity_type", query.entity_type);
  if (query.status !== "pending") params.set("status", query.status);
  return params.toString();
}

export function approvalApiFilters(query: ApprovalQueueQuery): ApprovalListFilters {
  return {
    entity_type: query.entity_type,
    status: query.status === "all" ? undefined : query.status,
    limit: 100,
  };
}
