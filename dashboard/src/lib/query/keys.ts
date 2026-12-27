import type {
  ApprovalListFilters,
  AuditListFilters,
  ExceptionListFilters,
  ExpectedWindowListFilters,
  ImportListFilters,
  PeriodListFilters,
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
    detail: (id: string) => ["runs", "detail", id] as const,
    summary: (id: string) => ["runs", "summary", id] as const,
  },
  imports: {
    all: () => ["imports"] as const,
    list: (filters: ImportListFilters = {}) =>
      ["imports", "list", normalizeFilters(filters)] as const,
    detail: (id: string) => ["imports", "detail", id] as const,
    errors: (id: string) => ["imports", "errors", id] as const,
  },
  approvals: {
    all: () => ["approvals"] as const,
    list: (filters: ApprovalListFilters = {}) =>
      ["approvals", "list", normalizeFilters(filters)] as const,
  },
  periods: {
    all: () => ["periods"] as const,
    list: (filters: PeriodListFilters = {}) =>
      ["periods", "list", normalizeFilters(filters)] as const,
  },
  accounts: {
    providerAccounts: () => ["accounts", "provider"] as const,
    bankAccounts: () => ["accounts", "bank"] as const,
  },
  configuration: {
    feeSchedules: (providerAccountID: string) =>
      ["configuration", "fee-schedules", providerAccountID] as const,
    reservePolicies: (providerAccountID: string) =>
      ["configuration", "reserve-policies", providerAccountID] as const,
    expectedWindows: (filters: ExpectedWindowListFilters = {}) =>
      ["configuration", "expected-windows", normalizeFilters(filters)] as const,
    matchingRules: (layer?: string) =>
      ["configuration", "rules", layer ?? "all"] as const,
  },
  apiKeys: {
    all: () => ["api-keys"] as const,
  },
  joinRequests: {
    all: () => ["join-requests"] as const,
    pending: () => ["join-requests", "pending"] as const,
  },
  organization: {
    current: () => ["organization"] as const,
  },
  audit: {
    all: () => ["audit"] as const,
    list: (filters: AuditListFilters = {}) =>
      ["audit", "list", normalizeFilters(filters)] as const,
  },
} as const;
