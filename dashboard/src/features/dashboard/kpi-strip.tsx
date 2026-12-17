import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";

import type { ReportSummary } from "@/api/client";
import { formatCount, formatMinor, formatPercent } from "@/lib/format/money";
import { fontFamilies, ledgerPalette } from "@/theme/tokens";

function KpiCell({
  label,
  value,
  note,
  emphasis = false,
}: {
  label: string;
  value: string;
  note: string;
  emphasis?: boolean;
}) {
  return (
    <Box sx={{ backgroundColor: "background.paper", px: 2.25, py: 2 }}>
      <Typography
        sx={{
          fontSize: "0.7rem",
          fontWeight: 600,
          letterSpacing: "0.03em",
          textTransform: "uppercase",
          color: "text.secondary",
        }}
      >
        {label}
      </Typography>
      <Typography
        component="p"
        sx={{
          mt: 0.75,
          fontFamily: fontFamilies.mono,
          fontSize: { xs: "1.05rem", md: "1.25rem" },
          fontWeight: 600,
          lineHeight: 1.2,
          fontVariantNumeric: "tabular-nums",
          color: emphasis ? ledgerPalette.rust : "text.primary",
        }}
      >
        {value}
      </Typography>
      <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.75 }}>
        {note}
      </Typography>
    </Box>
  );
}

export function DashboardKpiStrip({ summary }: { summary: ReportSummary }) {
  const hasExceptions = summary.exception_count > 0;
  return (
    <Paper
      component="section"
      aria-label="Lima angka utama"
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "repeat(2, minmax(0, 1fr))", md: "repeat(5, minmax(0, 1fr))" },
        gap: "1px",
        backgroundColor: "divider",
        overflow: "hidden",
        "& > :last-child": {
          gridColumn: { xs: "1 / -1", md: "auto" },
        },
      }}
    >
      <KpiCell
        label="Expected"
        value={formatMinor(summary.expected_minor)}
        note="Total expected payment"
      />
      <KpiCell
        label="Matched"
        value={formatMinor(summary.matched_minor)}
        note={`Match rate ${formatPercent(summary.match_rate)}`}
      />
      <KpiCell
        label="Pending"
        value={formatMinor(summary.pending_minor)}
        note="Belum tercocokkan"
      />
      <KpiCell
        label="Exception"
        value={formatCount(summary.exception_count)}
        note={`${formatMinor(summary.exception_minor)} nominal terbuka`}
        emphasis={hasExceptions}
      />
      <KpiCell
        label="Bank awaiting"
        value={formatMinor(summary.bank_awaiting_minor)}
        note="Bank credit belum match"
      />
    </Paper>
  );
}
