import { z } from "zod";

export const importUploadSchema = z.object({
  source_type: z.enum(["provider_report", "bank_statement"]),
  account_id: z.string().trim().min(1, "Pilih akun tujuan import."),
  file: z.custom<File | null>(
    (value) => typeof File !== "undefined" && value instanceof File,
    "File wajib dipilih.",
  ),
});

export type ImportUploadValues = z.infer<typeof importUploadSchema>;
