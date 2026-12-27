import { describe, expect, it } from "vitest";

import { safeRedirectPath } from "@/lib/auth/redirect";

import { activeNavItem, visibleNavItems } from "./nav-items";

describe("menu berdasarkan role", () => {
  it("analyst melihat menu operasional tanpa approvals", () => {
    const labels = visibleNavItems(["analyst"]).map((item) => item.label);
    expect(labels).toContain("Dashboard");
    expect(labels).toContain("Exceptions");
    expect(labels).toContain("Ingestion");
    expect(labels).not.toContain("Approvals");
    expect(labels).toContain("Settings");
  });

  it("supervisor melihat approvals", () => {
    const labels = visibleNavItems(["supervisor"]).map((item) => item.label);
    expect(labels).toContain("Approvals");
    expect(labels).toContain("Periods");
  });

  it("admin superuser melihat seluruh menu", () => {
    const labels = visibleNavItems(["admin"]).map((item) => item.label);
    expect(labels).toContain("Approvals");
    expect(labels).toContain("Periods");
    expect(labels).toContain("Settings");
  });

  it("menandai menu aktif berdasarkan prefix path", () => {
    expect(activeNavItem("/exceptions/abc")?.label).toBe("Exceptions");
    expect(activeNavItem("/dashboard")?.label).toBe("Dashboard");
    expect(activeNavItem("/unknown")).toBeUndefined();
  });
});

describe("safeRedirectPath", () => {
  it("hanya menerima path internal", () => {
    expect(safeRedirectPath("/exceptions?status=open")).toBe("/exceptions?status=open");
    expect(safeRedirectPath("https://evil.example")).toBe("/dashboard");
    expect(safeRedirectPath("//evil.example")).toBe("/dashboard");
    expect(safeRedirectPath("/login")).toBe("/dashboard");
    expect(safeRedirectPath(undefined)).toBe("/dashboard");
  });
});
