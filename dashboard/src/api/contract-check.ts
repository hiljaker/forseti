import type { components } from "./schema";

// Kontrak dibekukan di api/openapi.yaml. File ini memastikan tipe hasil generate
// tetap bisa dipakai untuk payload utama dashboard saat typecheck dijalankan.
type LoginRequest = components["schemas"]["LoginRequest"];
type AuthResponse = components["schemas"]["AuthResponse"];
type RegisterRequest = components["schemas"]["RegisterRequest"];
type JoinRequestCreate = components["schemas"]["JoinRequestCreate"];
type JoinRequest = components["schemas"]["JoinRequest"];
type ExceptionSummary = components["schemas"]["ExceptionSummary"];
type ReportSummary = components["schemas"]["ReportSummary"];

export const loginRequestExample = {
  organization_slug: "nus",
  email: "analyst@example.test",
  password: "forsetti-demo",
} satisfies LoginRequest;

export const authResponseExample = {
  auth_type: "session",
  user: {
    id: "11111111-1111-4111-8111-000000000001",
    email: "analyst@example.test",
    name: "Nusantara Analyst",
  },
  organization: {
    id: "11111111-1111-4111-8111-000000000002",
    slug: "nus",
    name: "Nusantara Demo",
  },
  roles: ["analyst"],
  onboarding: { completed: true },
} satisfies AuthResponse;

export const registerRequestExample = {
  organization_name: "Nusantara Baru",
  organization_slug: "nusantara-baru",
  name: "Owner Baru",
  email: "owner@example.test",
  password: "rahasia-panjang",
  seed_demo_data: true,
} satisfies RegisterRequest;

export const joinRequestCreateExample = {
  organization_slug: "nus",
  name: "Join User",
  email: "join@example.test",
  password: "rahasia-panjang",
} satisfies JoinRequestCreate;

export const joinRequestExample = {
  id: "11111111-1111-4111-8111-000000000020",
  email: "join@example.test",
  name: "Join User",
  status: "pending",
  assigned_role: null,
  requested_at: "2026-12-28T03:00:00Z",
  reviewed_at: null,
} satisfies JoinRequest;

export const exceptionSummaryExample = {
  id: "11111111-1111-4111-8111-000000000010",
  layer: "bank",
  type: "unallocated_payout",
  reason_code: "UNALLOCATED_PAYOUT",
  severity: "high",
  status: "in_review",
  entity_type: "payout",
  entity_id: "11111111-1111-4111-8111-000000000017",
  currency: "IDR",
  opened_at: "2026-12-18T02:15:00Z",
  aging_days: 1,
  aging_bucket: "1-3d",
  is_overdue: false,
  is_escalated: false,
} satisfies ExceptionSummary;

export const reportSummaryExample = {
  filters: {},
  expected_minor: 1_500_000,
  matched_minor: 1_000_000,
  pending_minor: 500_000,
  exception_count: 2,
  exception_minor: 505_000,
  bank_awaiting_minor: 1_000_000,
  match_rate: 66.67,
  layers: [],
} satisfies ReportSummary;
