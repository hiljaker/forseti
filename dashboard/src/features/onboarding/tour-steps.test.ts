import { describe, expect, it } from "vitest";

import { buildTourSteps } from "./tour-steps";

describe("buildTourSteps", () => {
  it("memakai navigasi desktop dan menyebut modul sesuai permission", () => {
    const steps = buildTourSteps({ roles: ["admin"], isDesktop: true });
    expect(steps.map((step) => step.target)).toEqual([
      "#dashboard-header",
      "#dashboard-position",
      "#dashboard-exceptions",
      "#main-nav",
    ]);
    const navContent = String(steps[3]?.content);
    expect(navContent).toContain("Approvals");
    expect(navContent).toContain("tab Pengguna");
  });

  it("memakai tombol menu mobile dan tidak menyebut modul tanpa izin", () => {
    const steps = buildTourSteps({ roles: ["analyst"], isDesktop: false });
    expect(steps[3]?.target).toBe("#mobile-menu-button");
    const navContent = String(steps[3]?.content);
    expect(navContent).not.toContain("Approvals");
    expect(navContent).not.toContain("tab Pengguna");
    expect(navContent).toContain("Ingestion");
  });

  it("menyebut role pengguna di langkah pertama", () => {
    const steps = buildTourSteps({ roles: ["supervisor"], isDesktop: true });
    expect(String(steps[0]?.content)).toContain("supervisor");
  });
});
