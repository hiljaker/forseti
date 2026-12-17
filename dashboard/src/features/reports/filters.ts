import type { ReportFilters } from "@/api/filters";

export type ReportSection = "aging" | "settlement-variance" | "bank-status";

export type ReportsQuery = {
  section: ReportSection;
  period_id?: string | undefined;
  provider_account_id?: string | undefined;
  layer?: string | undefined;
};

export const reportSections: { value: ReportSection; label: string }[] = [
  { value: "aging", label: "Exception aging" },
  { value: "settlement-variance", label: "Settlement variance" },
  { value: "bank-status", label: "Bank status" },
];

export const reportLayerValues = ["payment", "settlement", "bank"] as const;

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

export function parseReportsSearchParams(
  params: Record<string, string | string[] | undefined>,
): ReportsQuery {
  const rawSection = clean(firstValue(params.section))?.toLowerCase();
  const section = reportSections.find((item) => item.value === rawSection)?.value ?? "aging";
  const layer = clean(firstValue(params.layer))?.toLowerCase();
  return {
    section,
    period_id: clean(firstValue(params.period_id)),
    provider_account_id: clean(firstValue(params.provider_account_id)),
    layer: reportLayerValues.find((value) => value === layer),
  };
}

export function buildReportsQueryString(query: ReportsQuery): string {
  const params = new URLSearchParams();
  if (query.section !== "aging") params.set("section", query.section);
  if (query.period_id) params.set("period_id", query.period_id);
  if (query.provider_account_id) params.set("provider_account_id", query.provider_account_id);
  if (query.layer) params.set("layer", query.layer);
  return params.toString();
}

export function reportsApiFilters(query: ReportsQuery): ReportFilters {
  return {
    period_id: query.period_id,
    provider_account_id: query.provider_account_id,
    layer: query.layer,
  };
}

export function reportExportHref(
  type: "exception-aging" | "settlement-variance" | "bank-status",
  filters: ReportFilters,
): string {
  const params = new URLSearchParams();
  params.set("type", type);
  params.set("format", "csv");
  if (filters.period_id) params.set("period_id", filters.period_id);
  if (filters.provider_account_id) params.set("provider_account_id", filters.provider_account_id);
  if (filters.layer) params.set("layer", filters.layer);
  return `/api/proxy/v1/reports/export?${params.toString()}`;
}
