import type { AxiosInstance, AxiosRequestConfig } from "axios";

import type {
  ApprovalListFilters,
  AuditListFilters,
  ExceptionListFilters,
  ExpectedWindowListFilters,
  ImportListFilters,
  PeriodListFilters,
  ReportFilters,
  RunListFilters,
} from "./filters";
import { getJson, patchJson, postJson, postNoContent, toQueryParams } from "./http";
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
export type ReconciliationRunSummary = Schemas["ReconciliationRunSummary"];
export type ImportBatch = Schemas["ImportBatch"];
export type ImportRowError = Schemas["ImportRowError"];
export type ImportUpload = Schemas["ImportUpload"];
export type Approval = Schemas["Approval"];
export type Period = Schemas["Period"];
export type ProviderAccount = Schemas["ProviderAccount"];
export type BankAccount = Schemas["BankAccount"];
export type FeeSchedule = Schemas["FeeSchedule"];
export type ReservePolicy = Schemas["ReservePolicy"];
export type ExpectedWindow = Schemas["ExpectedWindow"];
export type MatchingRule = Schemas["MatchingRule"];
export type APIKey = Schemas["APIKey"];
export type Organization = Schemas["Organization"];
export type AuditEvent = Schemas["AuditEvent"];
export type ExceptionAssignRequest = Schemas["ExceptionAssignRequest"];
export type ExceptionActionRequest = Schemas["ExceptionActionRequest"];
export type ExceptionActionResult = Schemas["ExceptionActionResult"];
export type ExceptionReopenRequest = Schemas["ExceptionReopenRequest"];
export type ApprovalDecisionResult = Schemas["ApprovalDecisionResult"];
export type JoinRequest = Schemas["JoinRequest"];
export type JoinRequestList = Schemas["JoinRequestList"];
export type OnboardingState = Schemas["OnboardingState"];
export type RoleName = Schemas["RoleName"];

function listConfig(
  params: Record<string, string | number | boolean | null | undefined>,
  signal?: AbortSignal,
): AxiosRequestConfig {
  return {
    params: toQueryParams(params),
    ...(signal ? { signal } : {}),
  };
}

function itemConfig(signal?: AbortSignal): AxiosRequestConfig | undefined {
  return signal ? { signal } : undefined;
}

export function createApiClient(http: AxiosInstance) {
  return {
    auth: {
      login: (payload: Schemas["LoginRequest"]) =>
        postJson<AuthResponse>(http, "/v1/auth/login", payload),
      logout: () => postNoContent(http, "/v1/auth/logout"),
      me: () => getJson<MeResponse>(http, "/v1/me"),
      register: (payload: Schemas["RegisterRequest"]) =>
        postJson<AuthResponse>(http, "/v1/auth/register", payload),
      createJoinRequest: (payload: Schemas["JoinRequestCreate"]) =>
        postJson<JoinRequest>(http, "/v1/auth/join-requests", payload),
      completeOnboarding: () =>
        postJson<OnboardingState>(http, "/v1/me/onboarding/complete"),
    },
    joinRequests: {
      list: (signal?: AbortSignal) =>
        getJson<JoinRequestList>(http, "/v1/join-requests", itemConfig(signal)),
      approve: (id: string, role: RoleName) =>
        postJson<JoinRequest>(http, `/v1/join-requests/${encodeURIComponent(id)}/approve`, {
          role,
        }),
      reject: (id: string) =>
        postJson<JoinRequest>(http, `/v1/join-requests/${encodeURIComponent(id)}/reject`),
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
          itemConfig(signal),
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
      get: (id: string, signal?: AbortSignal) =>
        getJson<ReconciliationRun>(
          http,
          `/v1/reconciliation-runs/${encodeURIComponent(id)}`,
          itemConfig(signal),
        ),
      summary: (id: string, signal?: AbortSignal) =>
        getJson<ReconciliationRunSummary>(
          http,
          `/v1/reconciliation-runs/${encodeURIComponent(id)}/summary`,
          itemConfig(signal),
        ),
      create: (payload: Schemas["ReconciliationRunCreate"]) =>
        postJson<Schemas["ReconciliationRunAccepted"]>(http, "/v1/reconciliation-runs", payload),
      rerun: (id: string) =>
        postJson<Schemas["ReconciliationRerun"]>(
          http,
          `/v1/reconciliation-runs/${encodeURIComponent(id)}/rerun`,
        ),
    },
    imports: {
      list: (filters: ImportListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["ImportList"]>(http, "/v1/imports", listConfig(filters, signal)),
      get: (id: string, signal?: AbortSignal) =>
        getJson<ImportBatch>(http, `/v1/imports/${encodeURIComponent(id)}`, itemConfig(signal)),
      errors: (id: string, signal?: AbortSignal) =>
        getJson<Schemas["ImportErrorList"]>(
          http,
          `/v1/imports/${encodeURIComponent(id)}/errors`,
          itemConfig(signal),
        ),
      upload: (formData: FormData) => postJson<ImportUpload>(http, "/v1/imports", formData),
      presign: (payload: Schemas["ImportPresignRequest"]) =>
        postJson<Schemas["ImportPresignedUpload"]>(http, "/v1/import-uploads", payload),
      complete: (payload: Schemas["ImportPresignCompleteRequest"]) =>
        postJson<Schemas["ImportUpload"]>(http, "/v1/import-uploads/complete", payload),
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
    periods: {
      list: (filters: PeriodListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["PeriodList"]>(http, "/v1/periods", listConfig(filters, signal)),
      get: (id: string, signal?: AbortSignal) =>
        getJson<Period>(http, `/v1/periods/${encodeURIComponent(id)}`, itemConfig(signal)),
      create: (payload: Schemas["PeriodCreateRequest"]) =>
        postJson<Period>(http, "/v1/periods", payload),
      close: (id: string, note?: string) =>
        postJson<Schemas["PeriodCloseResult"]>(
          http,
          `/v1/periods/${encodeURIComponent(id)}/close`,
          note ? { note } : {},
        ),
      requestReopen: (id: string, payload: Schemas["PeriodReopenRequest"]) =>
        postJson<Schemas["PeriodReopenResult"]>(
          http,
          `/v1/periods/${encodeURIComponent(id)}/request-reopen`,
          payload,
        ),
      lateData: (id: string, payload: Schemas["PeriodLateDataRequest"]) =>
        postJson<Schemas["PeriodLateDataResult"]>(
          http,
          `/v1/periods/${encodeURIComponent(id)}/late-data`,
          payload,
        ),
    },
    accounts: {
      listProviderAccounts: (signal?: AbortSignal) =>
        getJson<Schemas["ProviderAccountList"]>(http, "/v1/provider-accounts", itemConfig(signal)),
      createProviderAccount: (payload: Schemas["ProviderAccountCreate"]) =>
        postJson<ProviderAccount>(http, "/v1/provider-accounts", payload),
      updateProviderAccount: (id: string, payload: Schemas["ProviderAccountUpdate"]) =>
        patchJson<ProviderAccount>(
          http,
          `/v1/provider-accounts/${encodeURIComponent(id)}`,
          payload,
        ),
      listBankAccounts: (signal?: AbortSignal) =>
        getJson<Schemas["BankAccountList"]>(http, "/v1/bank-accounts", itemConfig(signal)),
      createBankAccount: (payload: Schemas["BankAccountCreate"]) =>
        postJson<BankAccount>(http, "/v1/bank-accounts", payload),
      updateBankAccount: (id: string, payload: Schemas["BankAccountUpdate"]) =>
        patchJson<BankAccount>(http, `/v1/bank-accounts/${encodeURIComponent(id)}`, payload),
    },
    configuration: {
      listFeeSchedules: (providerAccountID: string, signal?: AbortSignal) =>
        getJson<Schemas["FeeScheduleList"]>(
          http,
          `/v1/provider-accounts/${encodeURIComponent(providerAccountID)}/fee-schedules`,
          itemConfig(signal),
        ),
      createFeeSchedule: (providerAccountID: string, payload: Schemas["FeeScheduleCreate"]) =>
        postJson<FeeSchedule>(
          http,
          `/v1/provider-accounts/${encodeURIComponent(providerAccountID)}/fee-schedules`,
          payload,
        ),
      updateFeeSchedule: (id: string, payload: Schemas["FeeScheduleUpdate"]) =>
        patchJson<FeeSchedule>(http, `/v1/fee-schedules/${encodeURIComponent(id)}`, payload),
      listReservePolicies: (providerAccountID: string, signal?: AbortSignal) =>
        getJson<Schemas["ReservePolicyList"]>(
          http,
          `/v1/provider-accounts/${encodeURIComponent(providerAccountID)}/reserve-policies`,
          itemConfig(signal),
        ),
      createReservePolicy: (providerAccountID: string, payload: Schemas["ReservePolicyCreate"]) =>
        postJson<ReservePolicy>(
          http,
          `/v1/provider-accounts/${encodeURIComponent(providerAccountID)}/reserve-policies`,
          payload,
        ),
      updateReservePolicy: (id: string, payload: Schemas["ReservePolicyUpdate"]) =>
        patchJson<ReservePolicy>(http, `/v1/reserve-policies/${encodeURIComponent(id)}`, payload),
      listExpectedWindows: (filters: ExpectedWindowListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["ExpectedWindowList"]>(
          http,
          "/v1/expected-windows",
          listConfig(filters, signal),
        ),
      createExpectedWindow: (payload: Schemas["ExpectedWindowCreate"]) =>
        postJson<ExpectedWindow>(http, "/v1/expected-windows", payload),
      updateExpectedWindow: (id: string, payload: Schemas["ExpectedWindowUpdate"]) =>
        patchJson<ExpectedWindow>(
          http,
          `/v1/expected-windows/${encodeURIComponent(id)}`,
          payload,
        ),
      listMatchingRules: (layer?: string, signal?: AbortSignal) => {
        const config = listConfig(layer ? { layer } : {}, signal);
        return getJson<Schemas["MatchingRuleList"]>(http, "/v1/rules", config);
      },
      createMatchingRule: (payload: Schemas["MatchingRuleCreate"]) =>
        postJson<MatchingRule>(http, "/v1/rules", payload),
      updateMatchingRule: (id: string, payload: Schemas["MatchingRuleUpdate"]) =>
        patchJson<MatchingRule>(http, `/v1/rules/${encodeURIComponent(id)}`, payload),
    },
    apiKeys: {
      list: (signal?: AbortSignal) =>
        getJson<Schemas["APIKeyList"]>(http, "/v1/api-keys", itemConfig(signal)),
      create: (payload: Schemas["APIKeyCreate"]) =>
        postJson<Schemas["APIKeyCreated"]>(http, "/v1/api-keys", payload),
      revoke: (id: string) =>
        postJson<APIKey>(http, `/v1/api-keys/${encodeURIComponent(id)}/revoke`),
    },
    organizations: {
      getCurrent: (signal?: AbortSignal) =>
        getJson<Organization>(http, "/v1/organization", itemConfig(signal)),
      updateCurrent: (payload: Schemas["OrganizationUpdate"]) =>
        patchJson<Organization>(http, "/v1/organization", payload),
    },
    audit: {
      list: (filters: AuditListFilters = {}, signal?: AbortSignal) =>
        getJson<Schemas["AuditEventList"]>(http, "/v1/audit-events", listConfig(filters, signal)),
    },
  };
}

export type ApiClient = ReturnType<typeof createApiClient>;
