import { describe, expect, it } from "vitest";

import {
  approvalApiFilters,
  buildApprovalQueryString,
  parseApprovalSearchParams,
} from "./filters";

describe("approval queue filters", () => {
  it("default status pending dan memvalidasi entity type", () => {
    expect(parseApprovalSearchParams({})).toEqual({ status: "pending" });
    expect(parseApprovalSearchParams({ status: "all", entity_type: "exception" })).toEqual({
      status: "all",
      entity_type: "exception",
    });
    expect(parseApprovalSearchParams({ status: "unknown", entity_type: "other" })).toEqual({
      status: "pending",
    });
  });

  it("membangun query string dan filter API", () => {
    expect(buildApprovalQueryString({ status: "pending" })).toBe("");
    expect(
      buildApprovalQueryString({ status: "all", entity_type: "period_reopen" }),
    ).toBe("entity_type=period_reopen&status=all");
    expect(approvalApiFilters({ status: "all" })).toEqual({
      entity_type: undefined,
      status: undefined,
      limit: 100,
    });
    expect(approvalApiFilters({ status: "pending", entity_type: "exception" })).toEqual({
      entity_type: "exception",
      status: "pending",
      limit: 100,
    });
  });
});
