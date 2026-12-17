import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import Link from "next/link";

import type { ReportSummary } from "@/api/client";
import { StatusDot } from "@/components/data/status-dot";
import { formatCount, formatMinor, formatPercent } from "@/lib/format/money";
import { fontFamilies, ledgerPalette } from "@/theme/tokens";

type LayerSummary = ReportSummary["layers"][number];

function MetricRow({ label, value, strong = false }: { label: string; value: string; strong?: boolean }) {
  return (
    <Box
      sx={{
        display: "flex",
        alignItems: "baseline",
        justifyContent: "space-between",
        gap: 2,
      }}
    >
      <Typography variant="body2" color="text.secondary">
        {label}
      </Typography>
      <Typography
        sx={{
          fontFamily: fontFamilies.mono,
          fontSize: "0.8rem",
          fontWeight: strong ? 600 : 500,
          fontVariantNumeric: "tabular-nums",
        }}
      >
        {value}
      </Typography>
    </Box>
  );
}

function RatioBar({ label, value }: { label: string; value: number }) {
  const clamped = Math.max(0, Math.min(100, value));
  return (
    <Box sx={{ mt: 0.5 }}>
      <Box sx={{ display: "flex", justifyContent: "space-between", gap: 1 }}>
        <Typography variant="caption" color="text.secondary">
          {label}
        </Typography>
        <Typography
          variant="caption"
          sx={{ fontFamily: fontFamilies.mono, fontVariantNumeric: "tabular-nums" }}
        >
          {formatPercent(clamped)}
        </Typography>
      </Box>
      <Box
        role="progressbar"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(clamped)}
        sx={{
          mt: 0.75,
          height: 6,
          borderRadius: 1,
          backgroundColor: ledgerPalette.paperMuted,
          overflow: "hidden",
        }}
      >
        <Box
          sx={{
            width: `${clamped}%`,
            height: "100%",
            backgroundColor: ledgerPalette.green,
            transition: "width 160ms cubic-bezier(0.2, 0, 0, 1)",
          }}
        />
      </Box>
    </Box>
  );
}

function LayerCard({
  title,
  layer,
  openExceptions,
  children,
  footerHref,
  footerLabel,
  ratio,
}: {
  title: string;
  layer: string;
  openExceptions: number;
  children: React.ReactNode;
  footerHref: string;
  footerLabel: string;
  ratio?: { label: string; value: number };
}) {
  return (
    <Paper
      component="section"
      aria-label={`Layer ${title}`}
      sx={{
        p: 2.25,
        display: "flex",
        flexDirection: "column",
        gap: 1.75,
        height: "100%",
        transition: "border-color 140ms cubic-bezier(0.2, 0, 0, 1)",
        "&:hover": { borderColor: "primary.main" },
      }}
    >
      <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 1 }}>
        <Box>
          <Typography variant="h3" component="h3">
            {title}
          </Typography>
          <Typography
            variant="caption"
            color="text.secondary"
            sx={{ fontFamily: fontFamilies.mono }}
          >
            {layer}
          </Typography>
        </Box>
        <StatusDot
          tone={openExceptions > 0 ? "warning" : "success"}
          label={`${formatCount(openExceptions)} open exception`}
        />
      </Box>

      <Box sx={{ display: "flex", flexDirection: "column", gap: 1 }}>{children}</Box>
      {ratio ? <RatioBar label={ratio.label} value={ratio.value} /> : null}
      <Box sx={{ mt: "auto", pt: 0.5 }}>
        <Link href={footerHref} className="link-accent" style={{ fontSize: "0.78rem" }}>
          {footerLabel}
        </Link>
      </Box>
    </Paper>
  );
}

export function DashboardLayerCards({ layers }: { layers: LayerSummary[] }) {
  const byLayer = new Map(layers.map((layer) => [layer.layer, layer]));
  const payment = byLayer.get("payment");
  const settlement = byLayer.get("settlement");
  const bank = byLayer.get("bank");

  const paymentRatio =
    payment && payment.expected_minor > 0
      ? (payment.matched_minor / payment.expected_minor) * 100
      : 0;

  return (
    <Box
      component="section"
      aria-label="Tiga lapis rekonsiliasi"
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "1fr", md: "repeat(3, minmax(0, 1fr))" },
        gap: 2,
      }}
    >
      <LayerCard
        title="Payment"
        layer="payment"
        openExceptions={payment?.open_exception_count ?? 0}
        footerHref="/exceptions?layer=payment"
        footerLabel="Lihat exception payment"
        ratio={{ label: "Rasio match", value: paymentRatio }}
      >
        <MetricRow
          label="Expected"
          value={formatMinor(payment?.expected_minor ?? 0)}
        />
        <MetricRow label="Matched" value={formatMinor(payment?.matched_minor ?? 0)} />
        <MetricRow label="Pending" value={formatMinor(payment?.pending_minor ?? 0)} />
      </LayerCard>

      <LayerCard
        title="Settlement"
        layer="settlement"
        openExceptions={settlement?.open_exception_count ?? 0}
        footerHref="/reports?section=settlement-variance"
        footerLabel="Lihat variance settlement"
      >
        <MetricRow label="Gross" value={formatMinor(settlement?.gross_minor ?? 0)} />
        <MetricRow label="Fee" value={formatMinor(settlement?.fee_minor ?? 0)} />
        <MetricRow label="Tax" value={formatMinor(settlement?.tax_minor ?? 0)} />
        <MetricRow
          label="Net"
          value={formatMinor(settlement?.net_minor ?? 0)}
          strong
        />
        <MetricRow
          label="Batch"
          value={`${formatCount(settlement?.batch_count ?? 0)} batch`}
        />
      </LayerCard>

      <LayerCard
        title="Bank"
        layer="bank"
        openExceptions={bank?.open_exception_count ?? 0}
        footerHref="/reports?section=bank-status"
        footerLabel="Lihat bank status"
      >
        <MetricRow
          label="Bank credit"
          value={formatMinor(bank?.bank_credit_minor ?? 0)}
        />
        <MetricRow
          label="Awaiting"
          value={formatMinor(bank?.bank_awaiting_minor ?? 0)}
          strong
        />
      </LayerCard>
    </Box>
  );
}
