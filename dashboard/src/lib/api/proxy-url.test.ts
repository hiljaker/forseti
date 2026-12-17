import { describe, expect, it } from "vitest";

import { normalizeApiError } from "@/api/http";

import { buildProxyUrl, ProxyPathError } from "./proxy-url";

describe("buildProxyUrl", () => {
  it("meneruskan path /v1 beserta query string", () => {
    const url = buildProxyUrl(
      "http://localhost:8080",
      ["v1", "exceptions", "abc"],
      "?status=open&limit=50",
    );
    expect(url.toString()).toBe("http://localhost:8080/v1/exceptions/abc?status=open&limit=50");
  });

  it("menolak path di luar /v1 dan path traversal", () => {
    expect(() => buildProxyUrl("http://localhost:8080", ["healthz"], "")).toThrow(ProxyPathError);
    expect(() => buildProxyUrl("http://localhost:8080", ["v1", "..", "admin"], "")).toThrow(
      ProxyPathError,
    );
    expect(() => buildProxyUrl("http://localhost:8080", ["v1", "auth", "login/extra"], "")).toThrow(
      ProxyPathError,
    );
    expect(() => buildProxyUrl("http://localhost:8080", [], "")).toThrow(ProxyPathError);
  });
});

describe("normalizeApiError", () => {
  it("memetakan error backend ke ApiError terstruktur", () => {
    const error = normalizeApiError({
      isAxiosError: true,
      response: {
        status: 400,
        data: {
          error: {
            code: "VALIDATION_ERROR",
            message: "invalid payload",
            field_errors: [{ field: "email", message: "must be an email" }],
            request_id: "req_1",
          },
        },
        headers: {},
      },
    });
    expect(error.status).toBe(400);
    expect(error.code).toBe("VALIDATION_ERROR");
    expect(error.fieldErrors).toHaveLength(1);
    expect(error.requestId).toBe("req_1");
  });

  it("memberi pesan jaringan saat server tidak dapat dihubungi", () => {
    const error = normalizeApiError({ isAxiosError: true, response: undefined });
    expect(error.status).toBe(0);
    expect(error.code).toBe("NETWORK_ERROR");
    expect(error.message).toContain("Tidak dapat terhubung");
  });
});
