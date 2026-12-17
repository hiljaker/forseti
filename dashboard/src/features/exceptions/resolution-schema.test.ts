import { describe, expect, it } from "vitest";

import { exceptionReopenSchema, exceptionResolutionSchema, parseEvidenceObject } from "./resolution-schema";

describe("exceptionResolutionSchema", () => {
  it("menerima resolusi penutup dengan evidence objek", () => {
    const result = exceptionResolutionSchema.safeParse({
      resolution_type: "accept_variance",
      reason_code: "BANK_FEE",
      note: "Selisih sesuai biaya bank",
      evidence: '{"bank_entry_id":"bne-1"}',
    });
    expect(result.success).toBe(true);
  });

  it("menolak evidence kosong, bukan objek, atau objek kosong untuk resolusi penutup", () => {
    for (const evidence of ["", "[]", "{}", "bukan-json"]) {
      const result = exceptionResolutionSchema.safeParse({
        resolution_type: "auto_matched",
        reason_code: "AMOUNT_MISMATCH",
        note: "Selesai",
        evidence,
      });
      expect(result.success, evidence).toBe(false);
    }
  });

  it("escalate boleh tanpa evidence", () => {
    const result = exceptionResolutionSchema.safeParse({
      resolution_type: "escalate",
      reason_code: "RULE_CONFLICT",
      note: "Perlu review supervisor",
      evidence: "",
    });
    expect(result.success).toBe(true);
  });
});

describe("exceptionReopenSchema", () => {
  it("wajib alasan dan evidence opsional harus objek", () => {
    expect(exceptionReopenSchema.safeParse({ reason: "", evidence: "" }).success).toBe(false);
    expect(exceptionReopenSchema.safeParse({ reason: "Data koreksi", evidence: "[]" }).success).toBe(false);
    expect(exceptionReopenSchema.safeParse({ reason: "Data koreksi", evidence: "" }).success).toBe(true);
  });
});

describe("parseEvidenceObject", () => {
  it("mengembalikan null untuk nilai non-objek", () => {
    expect(parseEvidenceObject("")).toBeNull();
    expect(parseEvidenceObject("[1]")).toBeNull();
    expect(parseEvidenceObject('{"a":1}')).toEqual({ a: 1 });
  });
});
