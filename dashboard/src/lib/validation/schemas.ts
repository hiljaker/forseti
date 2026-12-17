import { z } from "zod";

export const loginSchema = z.object({
  organization_slug: z
    .string()
    .trim()
    .min(1, "Slug organisasi wajib diisi.")
    .max(64, "Slug organisasi maksimal 64 karakter."),
  email: z.string().trim().min(1, "Email wajib diisi.").email("Format email tidak valid."),
  password: z.string().min(1, "Password wajib diisi."),
});

export type LoginValues = z.infer<typeof loginSchema>;
