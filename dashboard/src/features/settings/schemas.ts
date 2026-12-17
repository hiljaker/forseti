import { z } from "zod";

export const dateString = z
  .string()
  .trim()
  .regex(/^\d{4}-\d{2}-\d{2}$/, "Gunakan format YYYY-MM-DD.");

const decimalString = z
  .string()
  .trim()
  .min(1, "Wajib diisi.")
  .refine((value) => /^\d+(\.\d+)?$/.test(value), "Harus angka >= 0.");

const integerString = z
  .string()
  .trim()
  .min(1, "Wajib diisi.")
  .refine((value) => /^\d+$/.test(value), "Harus bilangan bulat >= 0.");

export const providerAccountCreateSchema = z.object({
  provider_code: z.enum(["alpha", "beta"]),
  name: z.string().trim().min(1, "Nama wajib diisi."),
  external_account_ref: z.string().trim().min(1, "External ref wajib diisi."),
});
export type ProviderAccountCreateValues = z.infer<typeof providerAccountCreateSchema>;

export const bankAccountCreateSchema = z.object({
  bank_name: z.string().trim().min(1, "Nama bank wajib diisi."),
  account_number_masked: z.string().trim().min(1, "Nomor rekening wajib diisi."),
  currency: z
    .string()
    .trim()
    .regex(/^[A-Za-z]{3}$/, "Gunakan kode currency 3 huruf, mis. IDR."),
});
export type BankAccountCreateValues = z.infer<typeof bankAccountCreateSchema>;

export const feeScheduleCreateSchema = z.object({
  percentage: decimalString,
  fixed_fee_minor: integerString,
  vat_rate: decimalString,
  withholding_rate: decimalString,
  withholding_basis: z.enum(["gross", "fee"]),
  fee_timing: z.enum(["at_settlement", "at_payout"]),
  fee_tolerance_minor: integerString,
  effective_from: dateString,
});
export type FeeScheduleCreateValues = z.infer<typeof feeScheduleCreateSchema>;

export const reservePolicyCreateSchema = z.object({
  basis: z.enum(["gross", "net"]),
  rate: decimalString,
  release_delay_days: integerString,
  release_frequency: z.enum(["daily", "weekly", "monthly"]),
  minimum_balance_minor: integerString,
  allowed_negative_minor: integerString,
  early_release_on_refund: z.enum(["false", "true"]),
  effective_from: dateString,
});
export type ReservePolicyCreateValues = z.infer<typeof reservePolicyCreateSchema>;

export const expectedWindowCreateSchema = z.object({
  provider_account_id: z.string().trim().min(1, "Pilih provider account."),
  payment_method: z.string().trim().min(1, "Payment method wajib diisi."),
  window_days: integerString,
  effective_from: dateString,
});
export type ExpectedWindowCreateValues = z.infer<typeof expectedWindowCreateSchema>;

const allowedOperators = [
  "eq",
  "neq",
  "in",
  "contains",
  "starts_with",
  "gte",
  "lte",
  "abs_diff_lte",
] as const;

const ruleConditionSchema = z.object({
  field: z.string().trim().min(1),
  operator: z.enum(allowedOperators),
  value: z.unknown(),
});

export function parseRuleConditions(raw: string): z.infer<typeof ruleConditionSchema>[] | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  const result = z.array(ruleConditionSchema).safeParse(parsed);
  return result.success ? result.data : null;
}

export const matchingRuleCreateSchema = z.object({
  layer: z.enum(["payment", "settlement", "bank"]),
  name: z.string().trim().min(1, "Nama rule wajib diisi."),
  priority: integerString,
  match_type: z.enum(["exact", "group", "candidate"]),
  tolerance_minor: integerString,
  conditions: z
    .string()
    .trim()
    .refine((value) => parseRuleConditions(value) !== null, "Harus array JSON valid."),
});
export type MatchingRuleCreateValues = z.infer<typeof matchingRuleCreateSchema>;

export const apiKeyCreateSchema = z.object({
  name: z.string().trim().min(1, "Nama key wajib diisi."),
  role: z.enum(["analyst", "supervisor", "admin"]),
});
export type APIKeyCreateValues = z.infer<typeof apiKeyCreateSchema>;

export const organizationUpdateSchema = z.object({
  name: z.string().trim().min(1, "Nama organisasi wajib diisi."),
  slug: z
    .string()
    .trim()
    .regex(/^[a-z0-9-]+$/, "Slug hanya boleh huruf kecil, angka, dan tanda hubung."),
});
export type OrganizationUpdateValues = z.infer<typeof organizationUpdateSchema>;
