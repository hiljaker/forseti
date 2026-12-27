import { describe, expect, it } from "vitest";

import { can, hasAnyRole, isRole } from "./permissions";

describe("permissions", () => {
  it("analyst tidak dapat approve dan admin superuser untuk seluruh permission", () => {
    expect(can(["analyst"], "financial.write")).toBe(true);
    expect(can(["analyst"], "exception.approve")).toBe(false);
    expect(can(["admin"], "financial.read")).toBe(true);
    expect(can(["admin"], "financial.write")).toBe(true);
    expect(can(["admin"], "exception.approve")).toBe(true);
    expect(can(["admin"], "approval.decide")).toBe(true);
    expect(can(["admin"], "period.close")).toBe(true);
    expect(can(["admin"], "organization.write")).toBe(true);
  });

  it("supervisor dapat approve, close period, dan menulis rule", () => {
    expect(can(["supervisor"], "approval.decide")).toBe(true);
    expect(can(["supervisor"], "period.close")).toBe(true);
    expect(can(["supervisor"], "config.rule.write")).toBe(true);
    expect(can(["supervisor"], "config.provider.write")).toBe(false);
  });

  it("role tidak dikenal ditolak", () => {
    expect(can(["owner"], "financial.read")).toBe(false);
    expect(can([], "financial.read")).toBe(false);
    expect(isRole("owner")).toBe(false);
    expect(hasAnyRole(["supervisor"], ["analyst", "supervisor"])).toBe(true);
  });
});
