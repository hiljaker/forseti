import { describe, expect, it } from "vitest";

import { formatDate, formatDateRange, formatDateTime, formatDuration } from "./date";
import { formatMinor, formatPercent, formatSignedMinor } from "./money";

function normalizeSpaces(value: string): string {
  return value.replace(/\u00a0/g, " ");
}

describe("format uang", () => {
  it("memformat rupiah tanpa desimal dan nilai kosong", () => {
    expect(normalizeSpaces(formatMinor(1_500_000))).toBe("Rp 1.500.000");
    expect(formatMinor(null)).toBe("-");
    expect(normalizeSpaces(formatSignedMinor(5_000))).toBe("+Rp 5.000");
    expect(normalizeSpaces(formatSignedMinor(-5_000))).toBe("-Rp 5.000");
    expect(normalizeSpaces(formatSignedMinor(0))).toBe("Rp 0");
    expect(formatPercent(66.666)).toBe("66,67%");
  });
});

describe("format tanggal", () => {
  it("memformat tanggal tanpa pergeseran zona waktu", () => {
    expect(formatDate("2026-12-18")).toBe("18 Des 2026");
    expect(formatDateRange("2026-12-01", "2026-12-31")).toBe("01 Des 2026 – 31 Des 2026");
  });

  it("memformat waktu dalam WIB dan durasi", () => {
    expect(formatDateTime("2026-12-18T02:15:00Z")).toMatch(/18 Des 2026, 09[.:]15 WIB/);
    expect(formatDateTime(null)).toBe("-");
    expect(formatDuration("2026-12-18T02:00:00Z", "2026-12-18T02:01:30Z")).toBe("1 mnt 30 dtk");
    expect(formatDuration("2026-12-18T02:01:30Z", "2026-12-18T02:00:00Z")).toBe("-");
  });
});
