import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";

import type { ReportSummary } from "@/api/client";
import { formatCount, formatMinor, formatPercent } from "@/lib/format/money";
import { fontFamilies, palette } from "@/theme/tokens";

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
    <Box sx={{ backgroundColor: palette.ink, px: { xs: 1.75, md: 2.25 }, py: { xs: 1.75, md: 2 } }}>
      <Typography
        component="p"
        sx={{
          fontSize: "0.875rem",
          fontWeight: 500,
          color: palette.onDarkMuted,
          lineHeight: 1.3,
        }}
      >
        {label}
      </Typography>
      <Typography
        component="p"
        sx={{
          mt: 0.75,
          fontFamily: fontFamilies.mono,
          fontSize: { xs: "1.0625rem", sm: "1.25rem", md: "1.5rem" },
          fontWeight: 600,
          lineHeight: 1.2,
          letterSpacing: "-0.02em",
          fontVariantNumeric: "tabular-nums",
          color: emphasis ? palette.dangerOnDark : palette.onDark,
        }}
      >
        {value}
      </Typography>
      <Typography
        component="p"
        sx={{ mt: 0.75, fontSize: "0.875rem", lineHeight: 1.35, color: palette.onDarkMuted }}
      >
        {note}
      </Typography>
    </Box>
  );
}

export function DashboardKpiStrip({ summary }: { summary: ReportSummary }) {
  const hasExceptions = summary.exception_count > 0;
  return (
    <Box
      component="section"
      aria-label="Lima angka utama"
      sx={{
        display: "grid",
        gridTemplateColumns: {
          xs: "repeat(2, minmax(0, 1fr))",
          md: "repeat(5, minmax(0, 1fr))",
        },
        gap: "1px",
        backgroundColor: palette.darkLine,
        borderTop: `1px solid ${palette.darkLine}`,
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
        note="Belum dicocokkan"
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
        note="Kredit bank belum dicocokkan"
      />
    </Box>
  );
}
