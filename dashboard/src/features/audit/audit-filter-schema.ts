import { z } from "zod";

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
const datePattern = /^\d{4}-\d{2}-\d{2}$/;

const optionalUuid = z
  .string()
  .trim()
  .refine((value) => value === "" || uuidPattern.test(value), "Harus UUID yang valid.");

const optionalDate = z
  .string()
  .trim()
  .refine((value) => value === "" || datePattern.test(value), "Gunakan format YYYY-MM-DD.");

export const auditFilterSchema = z
  .object({
    entity_type: z.string().trim().max(100, "Maksimal 100 karakter."),
    entity_id: optionalUuid,
    actor_id: optionalUuid,
    action: z.string().trim().max(200, "Maksimal 200 karakter."),
    from: optionalDate,
    to: optionalDate,
  })
  .superRefine((values, context) => {
    if (values.from && values.to && values.to < values.from) {
      context.addIssue({
        code: "custom",
        path: ["to"],
        message: "Tanggal akhir harus sama atau setelah tanggal awal.",
      });
    }
  });

export type AuditFilterValues = z.infer<typeof auditFilterSchema>;
