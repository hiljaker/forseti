import { queryOptions } from "@tanstack/react-query";

import type { ApiClient } from "@/api/client";
import type {
  ApprovalListFilters,
  ExceptionListFilters,
  ImportListFilters,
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
    importsList: (filters: ImportListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.imports.list(filters),
        queryFn: ({ signal }) => api.imports.list(filters, signal),
        staleTime: 30_000,
      }),
    approvalsList: (filters: ApprovalListFilters = {}) =>
      queryOptions({
        queryKey: queryKeys.approvals.list(filters),
        queryFn: ({ signal }) => api.approvals.list(filters, signal),
        staleTime: 15_000,
      }),
  };
}
