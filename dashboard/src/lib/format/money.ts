const idrFormatter = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
});

export function formatMinor(amountMinor: number | null | undefined, currency = "IDR"): string {
  if (amountMinor === null || amountMinor === undefined || Number.isNaN(amountMinor)) {
    return "-";
  }
  if (currency === "IDR") {
    return idrFormatter.format(amountMinor);
  }
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency,
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(amountMinor / 100);
}

export function formatSignedMinor(amountMinor: number | null | undefined, currency = "IDR"): string {
  if (amountMinor === null || amountMinor === undefined || Number.isNaN(amountMinor)) {
    return "-";
  }
  if (amountMinor === 0) {
    return formatMinor(0, currency);
  }
  const sign = amountMinor > 0 ? "+" : "-";
  return `${sign}${formatMinor(Math.abs(amountMinor), currency)}`;
}

export function formatPercent(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "-";
  }
  return `${new Intl.NumberFormat("id-ID", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(value)}%`;
}

export function formatCount(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "-";
  }
  return new Intl.NumberFormat("id-ID").format(value);
}
