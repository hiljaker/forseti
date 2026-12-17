import { z } from "zod";

const datePattern = /^\d{4}-\d{2}-\d{2}$/;

export const runCreateSchema = z
  .object({
    provider_account_id: z.string().trim().min(1, "Pilih provider account."),
    layer: z.enum(["payment", "bank"]),
    bank_account_id: z.string(),
    period_id: z.string(),
    from: z.string().trim().regex(datePattern, "Gunakan format YYYY-MM-DD."),
    to: z.string().trim().regex(datePattern, "Gunakan format YYYY-MM-DD."),
  })
  .superRefine((values, context) => {
    if (values.layer === "bank" && values.bank_account_id.trim() === "") {
      context.addIssue({
        code: "custom",
        path: ["bank_account_id"],
        message: "Bank account wajib dipilih untuk layer bank.",
      });
    }
    if (values.from && values.to && values.to < values.from) {
      context.addIssue({
        code: "custom",
        path: ["to"],
        message: "Tanggal selesai harus sama atau setelah tanggal mulai.",
      });
    }
  });

export type RunCreateValues = z.infer<typeof runCreateSchema>;
