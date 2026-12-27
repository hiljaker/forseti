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

const registrationEmailSchema = z
  .string()
  .trim()
  .min(1, "Email wajib diisi.")
  .max(254, "Email maksimal 254 karakter.")
  .email("Format email tidak valid.");

const registrationNameSchema = z
  .string()
  .trim()
  .min(1, "Nama wajib diisi.")
  .max(200, "Nama maksimal 200 karakter.");

const registrationPasswordSchema = z
  .string()
  .min(8, "Password minimal 8 karakter.")
  .refine(
    (value) => new TextEncoder().encode(value).length <= 72,
    "Password maksimal 72 byte.",
  );

const organizationSlugSchema = z
  .string()
  .trim()
  .min(1, "Slug organisasi wajib diisi.")
  .max(64, "Slug organisasi maksimal 64 karakter.")
  .regex(
    /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/,
    "Gunakan huruf kecil, angka, dan tanda hubung.",
  );

export const registerWorkspaceSchema = z.object({
  organization_name: z
    .string()
    .trim()
    .min(1, "Nama organisasi wajib diisi.")
    .max(120, "Nama organisasi maksimal 120 karakter."),
  organization_slug: organizationSlugSchema,
  name: registrationNameSchema,
  email: registrationEmailSchema,
  password: registrationPasswordSchema,
  seed_demo_data: z.boolean(),
});

export type RegisterWorkspaceValues = z.infer<typeof registerWorkspaceSchema>;

export const joinOrganizationSchema = z.object({
  organization_slug: organizationSlugSchema,
  name: registrationNameSchema,
  email: registrationEmailSchema,
  password: registrationPasswordSchema,
});

export type JoinOrganizationValues = z.infer<typeof joinOrganizationSchema>;
