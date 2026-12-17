import { describe, expect, it } from "vitest";

import {
  feeScheduleCreateSchema,
  matchingRuleCreateSchema,
  parseRuleConditions,
  reservePolicyCreateSchema,
} from "./schemas";

describe("settings schemas", () => {
  it("memvalidasi fee schedule dan reserve policy", () => {
    const fee = feeScheduleCreateSchema.safeParse({
      percentage: "0.025",
      fixed_fee_minor: "0",
      vat_rate: "0.11",
      withholding_rate: "0",
      withholding_basis: "gross",
      fee_timing: "at_settlement",
      fee_tolerance_minor: "100",
      effective_from: "2026-12-18",
    });
    expect(fee.success).toBe(true);
    const reserve = reservePolicyCreateSchema.safeParse({
      basis: "gross",
      rate: "0.05",
      release_delay_days: "90",
      release_frequency: "monthly",
      minimum_balance_minor: "0",
      allowed_negative_minor: "0",
      early_release_on_refund: "false",
      effective_from: "2026-12-18",
    });
    expect(reserve.success).toBe(true);
    expect(
      reservePolicyCreateSchema.safeParse({
        basis: "gross",
        rate: "-1",
        release_delay_days: "90",
        release_frequency: "monthly",
        minimum_balance_minor: "0",
        allowed_negative_minor: "0",
        early_release_on_refund: "false",
        effective_from: "2026-12-18",
      }).success,
    ).toBe(false);
  });

  it("memvalidasi conditions matching rule sebagai array kondisi", () => {
    expect(parseRuleConditions('[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]')).toHaveLength(1);
    expect(parseRuleConditions("{}")).toBeNull();
    expect(parseRuleConditions('[{"field":"x","operator":"between","value":1}]')).toBeNull();
    expect(
      matchingRuleCreateSchema.safeParse({
        layer: "payment",
        name: "Reference",
        priority: "1",
        match_type: "exact",
        tolerance_minor: "0",
        conditions: "[]",
      }).success,
    ).toBe(true);
  });
});
