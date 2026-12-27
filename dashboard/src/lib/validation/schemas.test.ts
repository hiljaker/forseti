import { describe, expect, it } from "vitest";

import { joinOrganizationSchema, registerWorkspaceSchema } from "./schemas";

describe("registerWorkspaceSchema", () => {
  const valid = {
    organization_name: "Nusantara Baru",
    organization_slug: "nusantara-baru",
    name: "Owner",
    email: "owner@example.test",
    password: "rahasia-panjang",
    seed_demo_data: false,
  };

  it("menerima input valid", () => {
    expect(registerWorkspaceSchema.safeParse(valid).success).toBe(true);
  });

  it("menolak slug dengan huruf besar atau spasi", () => {
    expect(
      registerWorkspaceSchema.safeParse({ ...valid, organization_slug: "Nusantara Baru" })
        .success,
    ).toBe(false);
  });

  it("menolak password kurang dari 8 karakter", () => {
    expect(
      registerWorkspaceSchema.safeParse({ ...valid, password: "pendek" }).success,
    ).toBe(false);
  });

  it("menolak password lebih dari 72 byte", () => {
    expect(
      registerWorkspaceSchema.safeParse({ ...valid, password: "a".repeat(73) }).success,
    ).toBe(false);
  });
});

describe("joinOrganizationSchema", () => {
  it("tidak membutuhkan nama organisasi", () => {
    const result = joinOrganizationSchema.safeParse({
      organization_slug: "nus",
      name: "Join User",
      email: "join@example.test",
      password: "rahasia-panjang",
    });
    expect(result.success).toBe(true);
  });
});
