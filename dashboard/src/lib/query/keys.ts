import type {
  ApprovalListFilters,
  ExceptionListFilters,
  ImportListFilters,
  ReportFilters,
  RunListFilters,
} from "@/api/filters";

export type QueryFilters = Record<string, string | number | undefined>;

function normalizeFilters(filters: QueryFilters): QueryFilters {
  const normalized: QueryFilters = {};
  for (const key of Object.keys(filters).sort()) {
    const value = filters[key];
    if (value !== undefined && value !== "") {
      normalized[key] = value;
    }
  }
  return normalized;
}

export const queryKeys = {
  me: () => ["me"] as const,
  exceptions: {
    all: () => ["exceptions"] as const,
    list: (filters: ExceptionListFilters = {}) =>
      ["exceptions", "list", normalizeFilters(filters)] as const,
    detail: (id: string) => ["exceptions", "detail", id] as const,
  },
  reports: {
    all: () => ["reports"] as const,
    summary: (filters: ReportFilters = {}) =>
      ["reports", "summary", normalizeFilters(filters)] as const,
    aging: (filters: ReportFilters = {}) =>
      ["reports", "aging", normalizeFilters(filters)] as const,
    settlementVariance: (filters: ReportFilters = {}) =>
      ["reports", "settlement-variance", normalizeFilters(filters)] as const,
    bankStatus: (filters: ReportFilters = {}) =>
      ["reports", "bank-status", normalizeFilters(filters)] as const,
  },
  runs: {
    all: () => ["runs"] as const,
    list: (filters: RunListFilters = {}) => ["runs", "list", normalizeFilters(filters)] as const,
  },
  imports: {
    all: () => ["imports"] as const,
    list: (filters: ImportListFilters = {}) =>
      ["imports", "list", normalizeFilters(filters)] as const,
  },
  approvals: {
    all: () => ["approvals"] as const,
    list: (filters: ApprovalListFilters = {}) =>
      ["approvals", "list", normalizeFilters(filters)] as const,
  },
} as const;
