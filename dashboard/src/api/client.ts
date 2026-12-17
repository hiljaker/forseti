import type { AxiosInstance, AxiosRequestConfig } from "axios";

import type {
  ApprovalListFilters,
  ExceptionListFilters,
  ImportListFilters,
  ReportFilters,
  RunListFilters,
} from "./filters";
import { getJson, postJson, postNoContent, toQueryParams } from "./http";
import type { components } from "./schema";

export type Schemas = components["schemas"];
export type AuthResponse = Schemas["AuthResponse"];
export type ApiKeyAuthResponse = Schemas["ApiKeyAuthResponse"];
export type MeResponse = AuthResponse | ApiKeyAuthResponse;
export type ExceptionSummary = Schemas["ExceptionSummary"];
export type ExceptionDetail = Schemas["ExceptionDetail"];
export type ReportSummary = Schemas["ReportSummary"];
export type ExceptionAgingReport = Schemas["ExceptionAgingReport"];
export type SettlementVarianceReport = Schemas["SettlementVarianceReport"];
export type BankStatusReport = Schemas["BankStatusReport"];
export type ReconciliationRun = Schemas["ReconciliationRun"];
export type ImportBatch = Schemas["ImportBatch"];
export type Approval = Schemas["Approval"];
export type ExceptionAssignRequest = Schemas["ExceptionAssignRequest"];
export type ExceptionActionRequest = Schemas["ExceptionActionRequest"];
export type ExceptionActionResult = Schemas["ExceptionActionResult"];
export type ExceptionReopenRequest = Schemas["ExceptionReopenRequest"];
export type ApprovalDecisionResult = Schemas["ApprovalDecisionResult"];

function listConfig(
  params: Record<string, string | number | boolean | null | undefined>,
  signal?: AbortSignal,
): AxiosRequestConfig {
  return {
    params: toQueryParams(params),
    ...(signal ? { signal } : {}),
  };
}

export function createApiClient(http: AxiosInstance) {
  return {
    auth: {
      login: (payload: Schemas["LoginRequest"]) =>
        postJson<AuthResponse>(http, "/v1/auth/login", payload),
      logout: () => postNoContent(http, "/v1/auth/logout"),
      me: () => getJson<MeResponse>(http, "/v1/me"),
    },
    reports: {
      summary: (filters: ReportFilters = {}, signal?: AbortSignal) =>
        getJson<ReportSummary>(http, "/v1/reports/summary", listConfig(filters, signal)),
      exceptionAging: (filters: ReportFilters = {}, signal?: AbortSignal) =>
        getJson<ExceptionAgingReport>(
          http,
          "/v1/reports/exceptions/aging",
          listConfig(filters, signal),
        ),
      settlementVariance: (filters: ReportFilters = {}, signal?: AbortSignal) =>
        getJson<SettlementVarianceReport>(
          http,
          "/v1/reports/settlement-variance",
          listConfig(filters, signal),
        ),
      bankStatus: (filters: ReportFilters = {}, signal?: AbortSignal) =>
        getJson<BankStatusReport>(http, "/v1/reports/bank-status", listConfig(filters, signal)),
    },
    exceptions: {
      list: (filters: ExceptionListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["ExceptionList"]>(
          http,
          "/v1/exceptions",
          listConfig(filters, signal),
        ),
      get: (id: string, signal?: AbortSignal) =>
        getJson<ExceptionDetail>(
          http,
          `/v1/exceptions/${encodeURIComponent(id)}`,
          signal ? { signal } : undefined,
        ),
      assign: (id: string, payload: ExceptionAssignRequest) =>
        postJson<ExceptionSummary>(
          http,
          `/v1/exceptions/${encodeURIComponent(id)}/assign`,
          payload,
        ),
      submitAction: (id: string, payload: ExceptionActionRequest) =>
        postJson<ExceptionActionResult>(
          http,
          `/v1/exceptions/${encodeURIComponent(id)}/actions`,
          payload,
        ),
      requestApproval: (id: string, payload: ExceptionActionRequest) =>
        postJson<ExceptionActionResult>(
          http,
          `/v1/exceptions/${encodeURIComponent(id)}/request-approval`,
          payload,
        ),
      reopen: (id: string, payload: ExceptionReopenRequest) =>
        postJson<ExceptionActionResult>(
          http,
          `/v1/exceptions/${encodeURIComponent(id)}/reopen`,
          payload,
        ),
    },
    runs: {
      list: (filters: RunListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["ReconciliationRunList"]>(
          http,
          "/v1/reconciliation-runs",
          listConfig(filters, signal),
        ),
    },
    imports: {
      list: (filters: ImportListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["ImportList"]>(http, "/v1/imports", listConfig(filters, signal)),
    },
    approvals: {
      list: (filters: ApprovalListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["ApprovalList"]>(http, "/v1/approvals", listConfig(filters, signal)),
      decide: (id: string, approve: boolean, note?: string) =>
        postJson<ApprovalDecisionResult>(
          http,
          `/v1/approvals/${encodeURIComponent(id)}/${approve ? "approve" : "reject"}`,
          note ? { note } : {},
        ),
    },
  };
}

export type ApiClient = ReturnType<typeof createApiClient>;
