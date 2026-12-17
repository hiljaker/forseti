export const exceptionReasonCodes = [
  "AMOUNT_MISMATCH",
  "BANK_BALANCE_MISMATCH",
  "BANK_FEE",
  "CURRENCY_MISMATCH",
  "DUPLICATE_TRANSACTION",
  "FEE_DISCREPANCY",
  "LATE_SETTLEMENT",
  "MISSING_INTERNAL_RECORD",
  "MISSING_PAYOUT",
  "MISSING_PROVIDER_RECORD",
  "NEGATIVE_RESERVE",
  "OVERPAYMENT",
  "PAYOUT_MISMATCH",
  "PAYOUT_PARTIAL_RETURN",
  "PAYOUT_RETURNED",
  "PERIOD_CLOSED_ADJUSTMENT",
  "RESERVE_BALANCE_MISMATCH",
  "RESERVE_MISMATCH",
  "RESERVE_NEGATIVE",
  "RESERVE_NEGATIVE_EXCEEDED",
  "RULE_CONFLICT",
  "STALE_ATTEMPT",
  "UNALLOCATED_PAYOUT",
  "UNDERPAYMENT",
  "UNKNOWN_ADJUSTMENT",
] as const;

export type ExceptionReasonCode = (typeof exceptionReasonCodes)[number];

export const exceptionResolutionTypes = [
  "auto_matched",
  "manual_match",
  "accept_variance",
  "refund",
  "write_off",
  "adjustment",
  "no_action",
  "reopen_period",
  "escalate",
] as const;

export type ExceptionResolutionType = (typeof exceptionResolutionTypes)[number];

export const resolutionTypeLabels: Record<ExceptionResolutionType, string> = {
  auto_matched: "Auto matched",
  manual_match: "Manual match",
  accept_variance: "Accept variance",
  refund: "Refund",
  write_off: "Write-off",
  adjustment: "Adjustment",
  no_action: "No action",
  reopen_period: "Reopen period",
  escalate: "Escalate ke in review",
};
