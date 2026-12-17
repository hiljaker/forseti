import { describe, expect, it } from "vitest";

import type {
  Approval,
  ExceptionAgingReport,
  ImportBatch,
  ReconciliationRun,
  ReportSummary,
} from "@/api/client";

import { buildAttentionItems } from "./attention";

const baseSummary: ReportSummary = {
  filters: {},
  expected_minor: 1_000_000,
  matched_minor: 1_000_000,
  pending_minor: 0,
  exception_count: 0,
  exception_minor: 0,
  bank_awaiting_minor: 0,
  match_rate: 100,
  layers: [],
};

const baseAging: ExceptionAgingReport = {
  as_of: "2026-12-18T00:00:00Z",
  filters: {},
  total: 0,
  buckets: [
    { bucket: "0-1d", count: 0 },
    { bucket: "1-3d", count: 0 },
    { bucket: "3-7d", count: 0 },
    { bucket: ">7d", count: 0 },
  ],
  by_severity: [
    { severity: "critical", count: 0 },
    { severity: "high", count: 0 },
    { severity: "medium", count: 0 },
    { severity: "low", count: 0 },
  ],
  by_layer: [
    { layer: "payment", count: 0 },
    { layer: "settlement", count: 0 },
    { layer: "bank", count: 0 },
  ],
};

describe("buildAttentionItems", () => {
  it("tidak menghasilkan item saat semua kondisi aman", () => {
    expect(buildAttentionItems({ summary: baseSummary, aging: baseAging })).toEqual([]);
  });

  it("mengumpulkan item prioritas dari exception, bank, run, import, dan approval", () => {
    const aging: ExceptionAgingReport = {
      ...baseAging,
      total: 4,
      buckets: baseAging.buckets.map((bucket) =>
        bucket.bucket === ">7d" ? { ...bucket, count: 2 } : bucket,
      ),
      by_severity: baseAging.by_severity.map((item) => {
        if (item.severity === "critical") return { ...item, count: 1 };
        if (item.severity === "high") return { ...item, count: 2 };
        return item;
      }),
    };
    const runs = [{ status: "failed" } as ReconciliationRun, { status: "completed" } as ReconciliationRun];
    const imports = [
      { status: "completed_with_errors", invalid_rows: 3 } as ImportBatch,
      { status: "completed", invalid_rows: 0 } as ImportBatch,
    ];
    const approvals = [{ status: "pending" } as Approval, { status: "approved" } as Approval];
    const items = buildAttentionItems({
      summary: { ...baseSummary, bank_awaiting_minor: 500_000 },
      aging,
      runs,
      imports,
      approvals,
    });
    expect(items.map((item) => item.id)).toEqual([
      "exception-critical",
      "exception-high",
      "exception-aging",
      "bank-awaiting",
      "run-failed",
      "import-errors",
      "approval-pending",
    ]);
    expect(items.every((item) => item.href.startsWith("/") && item.actionLabel.length > 0)).toBe(true);
  });
});
