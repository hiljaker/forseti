import { describe, expect, it } from "vitest";

import {
  buildReportsQueryString,
  parseReportsSearchParams,
  reportExportHref,
  reportsApiFilters,
} from "./filters";

describe("reports filters", () => {
  it("default section aging dan memvalidasi layer", () => {
    expect(parseReportsSearchParams({})).toEqual({
      section: "aging",
      period_id: undefined,
      provider_account_id: undefined,
      layer: undefined,
    });
    expect(
      parseReportsSearchParams({
        section: "bank-status",
        period_id: "p-1",
        provider_account_id: "pa-1",
        layer: "bank",
      }),
    ).toEqual({
      section: "bank-status",
      period_id: "p-1",
      provider_account_id: "pa-1",
      layer: "bank",
    });
    expect(parseReportsSearchParams({ section: "unknown", layer: "x" }).section).toBe("aging");
  });

  it("membangun query string, filter API, dan URL export CSV", () => {
    expect(
      buildReportsQueryString({
        section: "settlement-variance",
        period_id: "p-1",
        layer: "settlement",
      }),
    ).toBe("section=settlement-variance&period_id=p-1&layer=settlement");
    expect(
      reportsApiFilters({ section: "aging", period_id: "p-1", provider_account_id: "pa-1" }),
    ).toEqual({ period_id: "p-1", provider_account_id: "pa-1", layer: undefined });
    expect(
      reportExportHref("bank-status", { period_id: "p-1", layer: "bank" }),
    ).toBe("/api/proxy/v1/reports/export?type=bank-status&format=csv&period_id=p-1&layer=bank");
  });
});
