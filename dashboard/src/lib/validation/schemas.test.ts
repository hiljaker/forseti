import { describe, expect, it } from "vitest";

import { loginSchema } from "./schemas";

describe("loginSchema", () => {
  it("menerima kredensial yang valid dan men-trim input", () => {
    const result = loginSchema.parse({
      organization_slug: "  nus ",
      email: " analyst@example.test ",
      password: "forsetti-demo",
    });
    expect(result).toEqual({
      organization_slug: "nus",
      email: "analyst@example.test",
      password: "forsetti-demo",
    });
  });

  it("menolak field kosong dan email tidak valid", () => {
    const result = loginSchema.safeParse({
      organization_slug: " ",
      email: "bukan-email",
      password: "",
    });
    expect(result.success).toBe(false);
    if (!result.success) {
      const fields = result.error.issues.map((issue) => issue.path[0]);
      expect(fields).toEqual(["organization_slug", "email", "password"]);
    }
  });
});
