import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import Link from "next/link";

import type { ReportSummary } from "@/api/client";
import { formatCount, formatMinor, formatPercent } from "@/lib/format/money";
import { TieMark } from "@/components/data/status-dot";
import { fontFamilies, palette } from "@/theme/tokens";

function PositionRow({ label, value }: { label: string; value: string }) {
  return (
    <Box
      sx={{
        display: "flex",
        alignItems: "baseline",
        justifyContent: "space-between",
        gap: 2,
        py: 0.75,
        borderBottom: `1px solid ${palette.darkLine}`,
        "&:last-of-type": { borderBottom: 0, pb: 0 },
      }}
    >
      <Typography component="span" sx={{ fontSize: "0.75rem", color: palette.onDarkMuted }}>
        {label}
      </Typography>
      <Typography
        component="span"
        sx={{
          fontFamily: fontFamilies.mono,
          fontSize: "0.78rem",
          fontWeight: 500,
          fontVariantNumeric: "tabular-nums",
          color: palette.onDark,
          textAlign: "right",
        }}
      >
        {value}
      </Typography>
    </Box>
  );
}

export function DashboardPositionPanel({ summary }: { summary: ReportSummary }) {
  const clampedRate = Math.max(0, Math.min(100, summary.match_rate));

  return (
    <Paper
      className="on-dark"
      component="section"
      aria-label="Posisi rekonsiliasi"
      sx={{
        p: { xs: 2.5, md: 3 },
        backgroundColor: palette.ink,
        color: palette.onDark,
        borderColor: palette.ink,
        display: "flex",
        flexDirection: "column",
        height: "100%",
      }}
    >
      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 2,
        }}
      >
        <Typography variant="h3" component="h2" sx={{ color: palette.onDark }}>
          Posisi rekonsiliasi
        </Typography>
        <Link
          href="/reports"
          style={{
            color: palette.onDarkMuted,
            fontSize: "0.75rem",
            fontWeight: 500,
            textDecoration: "underline",
            textDecorationColor: palette.darkLine,
            textUnderlineOffset: 3,
          }}
        >
          Reports →
        </Link>
      </Box>

      <Box sx={{ mt: 2.5 }}>
        <Box sx={{ display: "flex", alignItems: "center", gap: 1.25 }}>
          <TieMark />
          <Typography
            component="p"
            sx={{
              fontFamily: fontFamilies.mono,
              fontSize: { xs: "2.25rem", md: "3rem" },
              fontWeight: 500,
              lineHeight: 1,
              letterSpacing: "-0.04em",
              fontVariantNumeric: "tabular-nums",
            }}
          >
            {formatPercent(summary.match_rate)}
          </Typography>
        </Box>
        <Typography
          sx={{
            mt: 1,
            maxWidth: "42ch",
            fontSize: "0.75rem",
            lineHeight: 1.5,
            color: palette.onDarkMuted,
          }}
        >
          Match rate nominal · {formatCount(summary.exception_count)} exception terbuka.
          Selesaikan exception sebelum menutup periode.
        </Typography>
        <Box
          role="progressbar"
          aria-label="Match rate nominal"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(clampedRate)}
          sx={{
            mt: 2,
            height: 6,
            borderRadius: 3,
            backgroundColor: palette.darkLine,
            overflow: "hidden",
          }}
        >
          <Box
            sx={{
              width: `${clampedRate}%`,
              height: "100%",
              backgroundColor: palette.tieAccent,
              transformOrigin: "left center",
              animation: "forseti-tie-fill 240ms cubic-bezier(0.2, 0, 0, 1) both",
            }}
          />
        </Box>
      </Box>

      <Box sx={{ mt: 2, display: "flex", flexDirection: "column" }}>
        <PositionRow label="Pending" value={formatMinor(summary.pending_minor)} />
        <PositionRow
          label="Exception"
          value={`${formatCount(summary.exception_count)} · ${formatMinor(summary.exception_minor)}`}
        />
        <PositionRow label="Bank awaiting" value={formatMinor(summary.bank_awaiting_minor)} />
      </Box>

    </Paper>
  );
}
