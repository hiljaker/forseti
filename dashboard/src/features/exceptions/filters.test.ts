import { describe, expect, it } from "vitest";

import type { ExceptionSummary } from "@/api/client";

import {
  buildExceptionQueryString,
  exceptionApiFilters,
  parseExceptionQueueSearchParams,
  sortExceptions,
} from "./filters";

describe("parseExceptionQueueSearchParams", () => {
  it("membaca filter, mengabaikan sort tidak dikenal, dan default terbaru", () => {
    expect(
      parseExceptionQueueSearchParams({
        layer: " Payment ",
        severity: "CRITICAL",
        status: "open",
        sort: "unknown",
        limit: "999",
      }),
    ).toEqual({
      layer: "payment",
      type: undefined,
      severity: "critical",
      status: "open",
      assignee_id: undefined,
      cursor: undefined,
      sort: "newest",
    });
  });

  it("menerima array search param dan membangun query string bersih", () => {
    const parsed = parseExceptionQueueSearchParams({
      type: ["amount_mismatch", "other"],
      sort: "oldest",
    });
    expect(parsed.type).toBe("amount_mismatch");
    expect(parsed.sort).toBe("oldest");
    const qs = buildExceptionQueryString({
      layer: "bank",
      severity: "high",
      cursor: "cursor-1",
      sort: "severity_desc",
    });
    expect(qs).toContain("layer=bank");
    expect(qs).toContain("severity=high");
    expect(qs).toContain("cursor=cursor-1");
    expect(qs).toContain("sort=severity_desc");
  });

  it("meneruskan filter API dengan limit", () => {
    expect(
      exceptionApiFilters(
        { layer: "payment", status: "open", sort: "newest", cursor: undefined },
        25,
      ),
    ).toEqual({
      layer: "payment",
      type: undefined,
      severity: undefined,
      status: "open",
      assignee_id: undefined,
      cursor: undefined,
      limit: 25,
    });
  });
});

describe("sortExceptions", () => {
  const items = [
    { id: "a", opened_at: "2026-12-01T00:00:00Z", amount_minor: 100, severity: "low" },
    { id: "b", opened_at: "2026-12-03T00:00:00Z", amount_minor: 500, severity: "critical" },
    { id: "c", opened_at: "2026-12-02T00:00:00Z", amount_minor: null, severity: "high" },
  ] as ExceptionSummary[];

  it("mengurutkan berdasarkan waktu, nominal, dan severity", () => {
    expect(sortExceptions(items, "newest").map((item) => item.id)).toEqual(["b", "c", "a"]);
    expect(sortExceptions(items, "oldest").map((item) => item.id)).toEqual(["a", "c", "b"]);
    expect(sortExceptions(items, "amount_desc").map((item) => item.id)).toEqual(["b", "a", "c"]);
    expect(sortExceptions(items, "severity_desc").map((item) => item.id)).toEqual(["b", "c", "a"]);
    expect(items.map((item) => item.id)).toEqual(["a", "b", "c"]);
  });
});
