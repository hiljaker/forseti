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
    list: (filters: QueryFilters = {}) => ["exceptions", "list", normalizeFilters(filters)] as const,
    detail: (id: string) => ["exceptions", "detail", id] as const,
  },
  reports: {
    all: () => ["reports"] as const,
    summary: (filters: QueryFilters = {}) => ["reports", "summary", normalizeFilters(filters)] as const,
    aging: (filters: QueryFilters = {}) => ["reports", "aging", normalizeFilters(filters)] as const,
    settlementVariance: (filters: QueryFilters = {}) =>
      ["reports", "settlement-variance", normalizeFilters(filters)] as const,
    bankStatus: (filters: QueryFilters = {}) => ["reports", "bank-status", normalizeFilters(filters)] as const,
  },
} as const;
