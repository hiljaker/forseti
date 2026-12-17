import { describe, expect, it } from "vitest";

import { stripCookieDomain } from "./proxy-cookie";

describe("stripCookieDomain", () => {
  it("menghapus Domain dan mempertahankan atribut cookie lain", () => {
    const result = stripCookieDomain(
      "forseti_session=token; Path=/; Domain=.forseti.example; HttpOnly; Secure; SameSite=Lax",
    );
    expect(result).toBe("forseti_session=token; Path=/; HttpOnly; Secure; SameSite=Lax");
  });

  it("menangani variasi kapitalisasi Domain", () => {
    const result = stripCookieDomain("a=1; domain=example.test; Path=/; SameSite=Lax");
    expect(result).toBe("a=1; Path=/; SameSite=Lax");
  });

  it("mengembalikan cookie tanpa perubahan jika tidak ada Domain", () => {
    const cookie = "forseti_session=token; Path=/; HttpOnly; Secure; SameSite=Lax";
    expect(stripCookieDomain(cookie)).toBe(cookie);
  });
});
