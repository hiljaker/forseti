import { queryOptions } from "@tanstack/react-query";

import type { ApiClient } from "@/api/client";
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

import { queryKeys } from "./keys";

export function createApiQueries(api: ApiClient) {
  return {
    me: () =>
      queryOptions({
        queryKey: queryKeys.me(),
        queryFn: () => api.auth.me(),
        staleTime: 5 * 60_000,
      }),
    reportsSummary: (filters: ReportFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.reports.summary(filters),
        queryFn: ({ signal }) => api.reports.summary(filters, signal),
        staleTime: 30_000,
      }),
    reportsAging: (filters: ReportFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.reports.aging(filters),
        queryFn: ({ signal }) => api.reports.exceptionAging(filters, signal),
        staleTime: 30_000,
      }),
    reportsSettlementVariance: (filters: ReportFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.reports.settlementVariance(filters),
        queryFn: ({ signal }) => api.reports.settlementVariance(filters, signal),
        staleTime: 30_000,
      }),
    reportsBankStatus: (filters: ReportFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.reports.bankStatus(filters),
        queryFn: ({ signal }) => api.reports.bankStatus(filters, signal),
        staleTime: 30_000,
      }),
    exceptionsList: (filters: ExceptionListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.exceptions.list(filters),
        queryFn: ({ signal }) => api.exceptions.list(filters, signal),
        staleTime: 15_000,
      }),
    exceptionDetail: (id: string) =>
      queryOptions({
        queryKey: queryKeys.exceptions.detail(id),
        queryFn: ({ signal }) => api.exceptions.get(id, signal),
        staleTime: 15_000,
      }),
    runsList: (filters: RunListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.runs.list(filters),
        queryFn: ({ signal }) => api.runs.list(filters, signal),
        staleTime: 15_000,
      }),
    runSummary: (id: string) =>
      queryOptions({
        queryKey: queryKeys.runs.summary(id),
        queryFn: ({ signal }) => api.runs.summary(id, signal),
        staleTime: 15_000,
      }),
    importsList: (filters: ImportListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.imports.list(filters),
        queryFn: ({ signal }) => api.imports.list(filters, signal),
        staleTime: 30_000,
      }),
    importDetail: (id: string) =>
      queryOptions({
        queryKey: queryKeys.imports.detail(id),
        queryFn: ({ signal }) => api.imports.get(id, signal),
        staleTime: 5_000,
      }),
    importErrors: (id: string) =>
      queryOptions({
        queryKey: queryKeys.imports.errors(id),
        queryFn: ({ signal }) => api.imports.errors(id, signal),
        staleTime: 15_000,
      }),
    approvalsList: (filters: ApprovalListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.approvals.list(filters),
        queryFn: ({ signal }) => api.approvals.list(filters, signal),
        staleTime: 15_000,
      }),
    periodsList: (filters: PeriodListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.periods.list(filters),
        queryFn: ({ signal }) => api.periods.list(filters, signal),
        staleTime: 30_000,
      }),
    providerAccounts: () =>
      queryOptions({
        queryKey: queryKeys.accounts.providerAccounts(),
        queryFn: ({ signal }) => api.accounts.listProviderAccounts(signal),
        staleTime: 5 * 60_000,
      }),
    bankAccounts: () =>
      queryOptions({
        queryKey: queryKeys.accounts.bankAccounts(),
        queryFn: ({ signal }) => api.accounts.listBankAccounts(signal),
        staleTime: 5 * 60_000,
      }),
    feeSchedules: (providerAccountID: string) =>
      queryOptions({
        queryKey: queryKeys.configuration.feeSchedules(providerAccountID),
        queryFn: ({ signal }) => api.configuration.listFeeSchedules(providerAccountID, signal),
        staleTime: 5 * 60_000,
      }),
    reservePolicies: (providerAccountID: string) =>
      queryOptions({
        queryKey: queryKeys.configuration.reservePolicies(providerAccountID),
        queryFn: ({ signal }) => api.configuration.listReservePolicies(providerAccountID, signal),
        staleTime: 5 * 60_000,
      }),
    expectedWindows: (filters: ExpectedWindowListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.configuration.expectedWindows(filters),
        queryFn: ({ signal }) => api.configuration.listExpectedWindows(filters, signal),
        staleTime: 5 * 60_000,
      }),
    matchingRules: (layer?: string) =>
      queryOptions({
        queryKey: queryKeys.configuration.matchingRules(layer),
        queryFn: ({ signal }) => api.configuration.listMatchingRules(layer, signal),
        staleTime: 5 * 60_000,
      }),
    apiKeys: () =>
      queryOptions({
        queryKey: queryKeys.apiKeys.all(),
        queryFn: ({ signal }) => api.apiKeys.list(signal),
        staleTime: 5 * 60_000,
      }),
    joinRequestsPending: () =>
      queryOptions({
        queryKey: queryKeys.joinRequests.pending(),
        queryFn: ({ signal }) => api.joinRequests.list(signal),
        staleTime: 15_000,
      }),
    organization: () =>
      queryOptions({
        queryKey: queryKeys.organization.current(),
        queryFn: ({ signal }) => api.organizations.getCurrent(signal),
        staleTime: 5 * 60_000,
      }),
    auditList: (filters: AuditListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.audit.list(filters),
        queryFn: ({ signal }) => api.audit.list(filters, signal),
        staleTime: 30_000,
      }),
  };
}
