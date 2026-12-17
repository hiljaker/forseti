import { z } from "zod";

const datePattern = /^\d{4}-\d{2}-\d{2}$/;

export const periodCreateSchema = z
  .object({
    start_date: z.string().trim().regex(datePattern, "Gunakan format YYYY-MM-DD."),
    end_date: z.string().trim().regex(datePattern, "Gunakan format YYYY-MM-DD."),
  })
  .superRefine((values, context) => {
    if (values.start_date && values.end_date && values.end_date < values.start_date) {
      context.addIssue({
        code: "custom",
        path: ["end_date"],
        message: "Tanggal selesai harus sama atau setelah tanggal mulai.",
      });
    }
  });

export type PeriodCreateValues = z.infer<typeof periodCreateSchema>;
