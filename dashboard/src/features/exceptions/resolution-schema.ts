import { z } from "zod";

import { exceptionReasonCodes, exceptionResolutionTypes } from "@/lib/domain/reasons";

const evidenceSchema = z
  .string()
  .trim()
  .superRefine((value, context) => {
    if (value === "") {
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(value);
    } catch {
      context.addIssue({
        code: "custom",
        message: "Evidence harus berupa JSON yang valid.",
      });
      return;
    }
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
      context.addIssue({
        code: "custom",
        message: "Evidence harus berupa objek JSON.",
      });
    }
  });

function isKnownReasonCode(value: string): boolean {
  return exceptionReasonCodes.some((code) => code === value);
}

export const exceptionResolutionSchema = z
  .object({
    resolution_type: z.enum(exceptionResolutionTypes),
    reason_code: z
      .string()
      .trim()
      .min(1, "Reason code wajib dipilih.")
      .refine(isKnownReasonCode, "Reason code tidak dikenal."),
    note: z.string().trim().min(1, "Catatan wajib diisi.").max(2000, "Catatan maksimal 2000 karakter."),
    evidence: evidenceSchema,
  })
  .superRefine((values, context) => {
    if (values.resolution_type === "escalate") {
      return;
    }
    if (values.evidence === "") {
      context.addIssue({
        code: "custom",
        path: ["evidence"],
        message: "Evidence wajib diisi untuk resolusi yang menutup exception.",
      });
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(values.evidence);
    } catch {
      return;
    }
    if (
      typeof parsed === "object" &&
      parsed !== null &&
      !Array.isArray(parsed) &&
      Object.keys(parsed).length === 0
    ) {
      context.addIssue({
        code: "custom",
        path: ["evidence"],
        message: "Evidence wajib berisi minimal satu field.",
      });
    }
  });

export type ExceptionResolutionValues = z.infer<typeof exceptionResolutionSchema>;

export const exceptionReopenSchema = z.object({
  reason: z.string().trim().min(1, "Alasan reopen wajib diisi.").max(1000, "Alasan maksimal 1000 karakter."),
  evidence: z
    .string()
    .trim()
    .superRefine((value, context) => {
      if (value === "") {
        return;
      }
      let parsed: unknown;
      try {
        parsed = JSON.parse(value);
      } catch {
        context.addIssue({ code: "custom", message: "Evidence harus berupa JSON yang valid." });
        return;
      }
      if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
        context.addIssue({ code: "custom", message: "Evidence harus berupa objek JSON." });
      }
    }),
});

export type ExceptionReopenValues = z.infer<typeof exceptionReopenSchema>;

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function parseEvidenceObject(raw: string): Record<string, unknown> | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    return null;
  }
  return isPlainRecord(parsed) ? parsed : null;
}
