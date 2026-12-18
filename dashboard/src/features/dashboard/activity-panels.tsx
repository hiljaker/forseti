"use client";

import Box from "@mui/material/Box";
import Divider from "@mui/material/Divider";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import Link from "next/link";
import type { ReactNode } from "react";

import type { ImportBatch, ReconciliationRun } from "@/api/client";
import { MiniBarChart, type MiniBarItem } from "@/components/data/mini-bar-chart";
import { StatusDot } from "@/components/data/status-dot";
import {
  importSourceLabel,
  importStatusLabel,
  importStatusTone,
  layerLabel,
  runStatusLabel,
  runStatusTone,
} from "@/lib/domain/status";
import { formatDateTime, formatDateRange, formatDuration } from "@/lib/format/date";
import { formatCount } from "@/lib/format/money";
import { fontFamilies, ledgerPalette } from "@/theme/tokens";

function PanelShell({
  title,
  linkHref,
  linkLabel,
  children,
}: {
  title: string;
  linkHref: string;
  linkLabel: string;
  children: ReactNode;
}) {
  return (
    <Paper component="section" sx={{ p: 2.5, height: "100%" }}>
      <Box
        sx={{
          display: "flex",
          alignItems: "baseline",
          justifyContent: "space-between",
          gap: 2,
        }}
      >
        <Typography variant="h3" component="h2">
          {title}
        </Typography>
        <Link href={linkHref} className="link-accent" style={{ fontSize: "0.78rem" }}>
          {linkLabel}
        </Link>
      </Box>
      {children}
    </Paper>
  );
}

export function RecentRunsPanel({ runs }: { runs: ReconciliationRun[] }) {
  const chartItems: MiniBarItem[] = [...runs]
    .slice(0, 6)
    .reverse()
    .map((run) => ({
      id: run.id,
      label: `${run.layer.slice(0, 3)}#${run.run_number}`,
      value: run.exception_count,
      color: run.exception_count > 0 ? ledgerPalette.rust : ledgerPalette.green,
    }));

  return (
    <PanelShell title="Run terakhir" linkHref="/runs" linkLabel="Semua runs">
      {runs.length === 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ mt: 2 }}>
          Belum ada reconciliation run. Trigger run dari halaman Runs setelah data
          provider diimpor.
        </Typography>
      ) : (
        <>
          <Stack spacing={0} sx={{ mt: 1.5 }} divider={<Divider flexItem />}>
            {runs.slice(0, 4).map((run) => (
              <Box
                key={run.id}
                sx={{
                  py: 1.25,
                  display: "flex",
                  alignItems: "flex-start",
                  justifyContent: "space-between",
                  gap: 2,
                }}
              >
                <Box sx={{ minWidth: 0 }}>
                  <StatusDot
                    tone={runStatusTone(run.status)}
                    label={`${layerLabel(run.layer)} #${run.run_number} · ${runStatusLabel(run.status)}`}
                  />
                  <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.5 }}>
                    {formatDateRange(run.range_from, run.range_to)} · {formatDateTime(run.created_at)}
                  </Typography>
                </Box>
                <Box sx={{ textAlign: "right", flexShrink: 0 }}>
                  <Typography sx={{ fontFamily: fontFamilies.mono, fontSize: "0.76rem" }}>
                    {formatCount(run.exception_count)} exception
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {formatDuration(run.started_at, run.finished_at)}
                  </Typography>
                </Box>
              </Box>
            ))}
          </Stack>
          {runs.length > 0 ? (
            <Box sx={{ mt: 2, pt: 2, borderTop: "1px solid", borderColor: "divider" }}>
              <MiniBarChart title="Exception per run" items={chartItems} />
            </Box>
          ) : null}
        </>
      )}
    </PanelShell>
  );
}

function importChartItems(imports: ImportBatch[]): MiniBarItem[] {
  const counts = new Map<string, number>();
  for (const item of imports) {
    counts.set(item.status, (counts.get(item.status) ?? 0) + 1);
  }
  const order = [
    ["completed", ledgerPalette.green],
    ["completed_with_errors", ledgerPalette.ochre],
    ["failed", ledgerPalette.rust],
    ["received", ledgerPalette.slate],
    ["parsing", ledgerPalette.slate],
    ["validating", ledgerPalette.slate],
  ] as const;
  return order
    .map(([status, color]) => ({
      label: importStatusLabel(status),
      value: counts.get(status) ?? 0,
      color,
    }))
    .filter((item) => item.value > 0);
}

export function RecentIngestionPanel({ imports }: { imports: ImportBatch[] }) {
  const chartItems = importChartItems(imports);
  return (
    <PanelShell title="Ingestion terbaru" linkHref="/ingestion" linkLabel="Lihat ingestion">
      {imports.length === 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ mt: 2 }}>
          Belum ada file yang diimpor. Upload laporan provider atau mutasi bank dari
          halaman Ingestion.
        </Typography>
      ) : (
        <Box
          sx={{
            mt: 2,
            display: "grid",
            gridTemplateColumns: { xs: "1fr", md: "minmax(0, 1.25fr) minmax(0, 0.75fr)" },
            gap: 3,
          }}
        >
          <Stack spacing={0} divider={<Divider flexItem />}>
            {imports.slice(0, 4).map((item) => (
              <Box
                key={item.id}
                sx={{
                  py: 1.25,
                  display: "flex",
                  alignItems: "flex-start",
                  justifyContent: "space-between",
                  gap: 2,
                }}
              >
                <Box sx={{ minWidth: 0 }}>
                  <Typography
                    sx={{
                      fontSize: "0.8rem",
                      fontWeight: 600,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {item.filename}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.25 }}>
                    {importSourceLabel(item.source_type)} · {formatDateTime(item.received_at)}
                  </Typography>
                </Box>
                <Box sx={{ textAlign: "right", flexShrink: 0 }}>
                  <StatusDot
                    tone={importStatusTone(item.status)}
                    label={importStatusLabel(item.status)}
                  />
                  <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.5 }}>
                    {formatCount(item.valid_rows)}/{formatCount(item.total_rows)} baris valid
                    {item.invalid_rows > 0 ? ` · ${formatCount(item.invalid_rows)} error` : ""}
                  </Typography>
                </Box>
              </Box>
            ))}
          </Stack>
          {chartItems.length > 0 ? (
            <Box>
              <MiniBarChart title="Status import" items={chartItems} />
            </Box>
          ) : null}
        </Box>
      )}
    </PanelShell>
  );
}
