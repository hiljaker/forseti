import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import Link from "next/link";

import type { ReportSummary } from "@/api/client";
import { formatCount, formatMinor, formatPercent } from "@/lib/format/money";
import { fontFamilies, palette } from "@/theme/tokens";

import { DashboardKpiStrip } from "./kpi-strip";

function ShareStat({ label, value }: { label: string; value: string }) {
  return (
    <Box>
      <Typography
        component="p"
        sx={{ fontSize: "0.875rem", lineHeight: 1.3, color: palette.onDarkMuted }}
      >
        {label}
      </Typography>
      <Typography
        component="p"
        sx={{
          mt: 0.5,
          fontFamily: fontFamilies.mono,
          fontSize: "0.9375rem",
          fontWeight: 500,
          fontVariantNumeric: "tabular-nums",
          color: palette.onDark,
        }}
      >
        {value}
      </Typography>
    </Box>
  );
}

export function DashboardPositionPanel({ summary }: { summary: ReportSummary }) {
  const clampedRate = Math.max(0, Math.min(100, summary.match_rate));
  const unmatchedRate = Math.max(0, 100 - clampedRate);

  return (
    <Paper
      className="on-dark"
      component="section"
      aria-label="Posisi rekonsiliasi"
      sx={{
        p: 0,
        overflow: "hidden",
        backgroundColor: palette.ink,
        color: palette.onDark,
        borderColor: palette.ink,
      }}
    >
      <Box
        sx={{
          p: { xs: 2.5, md: 3.5 },
          display: "grid",
          gridTemplateColumns: {
            xs: "1fr",
            md: "minmax(0, 1.15fr) minmax(0, 0.85fr)",
          },
          gap: { xs: 3, md: 0 },
        }}
      >
        <Box sx={{ pr: { md: 4 }, minWidth: 0 }}>
          <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 2 }}>
            <Typography
              variant="h3"
              component="h2"
              sx={{ color: palette.onDark, fontSize: "1.25rem" }}
            >
              Posisi rekonsiliasi
            </Typography>
            <Link href="/reports" className="link-on-dark" style={{ fontSize: "0.875rem" }}>
              Lihat laporan
            </Link>
          </Box>

          <Typography
            component="p"
            sx={{
              mt: { xs: 2.5, md: 3 },
              fontSize: { xs: "3.5rem", md: "5rem" },
              fontWeight: 600,
              lineHeight: 0.95,
              letterSpacing: "-0.05em",
              fontVariantNumeric: "tabular-nums",
            }}
          >
            {formatPercent(summary.match_rate)}
          </Typography>
          <Typography
            sx={{
              mt: 1.75,
              maxWidth: "44ch",
              fontSize: "0.875rem",
              lineHeight: 1.55,
              color: palette.onDarkMuted,
            }}
          >
            Match rate nominal dari seluruh expected payment pada cakupan laporan ini.
          </Typography>
        </Box>

        <Box
          sx={{
            pl: { md: 4 },
            borderLeft: { md: `1px solid ${palette.darkLine}` },
            borderTop: { xs: `1px solid ${palette.darkLine}`, md: 0 },
            pt: { xs: 2.5, md: 0 },
            display: "flex",
            flexDirection: "column",
            justifyContent: "center",
            minWidth: 0,
          }}
        >
          <Box sx={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 2 }}>
            <Typography
              component="p"
              sx={{ fontSize: "0.875rem", fontWeight: 500, color: palette.onDarkMuted }}
            >
              Pembagian expected payment
            </Typography>
            <Typography
              component="p"
              sx={{
                fontFamily: fontFamilies.mono,
                fontSize: "0.875rem",
                fontVariantNumeric: "tabular-nums",
                color: palette.onDarkMuted,
              }}
            >
              {formatPercent(clampedRate)} cocok
            </Typography>
          </Box>

          <Box
            role="progressbar"
            aria-label="Match rate nominal"
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(clampedRate)}
            sx={{
              mt: 1.25,
              height: 10,
              borderRadius: 1,
              backgroundColor: palette.darkLine,
              overflow: "hidden",
            }}
          >
            <Box
              sx={{
                width: `${clampedRate}%`,
                height: "100%",
                backgroundColor: palette.successOnDark,
                transformOrigin: "left center",
                animation: "forsetti-claim-fill 240ms cubic-bezier(0.2, 0, 0, 1) both",
              }}
            />
          </Box>

          <Box
            sx={{
              mt: 1.75,
              display: "grid",
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" },
              gap: 1.5,
            }}
          >
            <ShareStat label="Sudah cocok" value={`${formatPercent(clampedRate)} dari expected`} />
            <ShareStat label="Belum cocok" value={`${formatPercent(unmatchedRate)} dari expected`} />
          </Box>

          <Typography
            sx={{
              mt: 2,
              fontSize: "0.875rem",
              lineHeight: 1.5,
              color: palette.onDarkMuted,
            }}
          >
            {summary.exception_count > 0
              ? `${formatCount(summary.exception_count)} exception terbuka senilai ${formatMinor(summary.exception_minor)}. Selesaikan sebelum menutup periode.`
              : "Tidak ada exception terbuka."}
          </Typography>
        </Box>
      </Box>

      <DashboardKpiStrip summary={summary} />
    </Paper>
  );
}
