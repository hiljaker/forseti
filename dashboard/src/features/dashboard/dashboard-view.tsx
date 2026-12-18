"use client";

import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";

import type { ReportSummary } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { LinkButton } from "@/components/navigation/link-button";
import { layerLabel, runStatusLabel, runStatusTone } from "@/lib/domain/status";
import { formatDateTime } from "@/lib/format/date";
import { getBrowserQueries } from "@/lib/query/browser";

import { RecentIngestionPanel, RecentRunsPanel } from "./activity-panels";
import { buildAttentionItems } from "./attention";
import { DashboardExceptionsPanel } from "./exceptions-panel";
import { DashboardKpiStrip } from "./kpi-strip";
import { DashboardLayerCards } from "./layer-cards";
import { NeedsAttentionPanel } from "./needs-attention";
import { DashboardPositionPanel } from "./position-panel";

function errorMessage(error: unknown, fallback: string): string {
  return error ? normalizeApiError(error).message : fallback;
}

function LastRunNote({ lastRun }: { lastRun: ReportSummary["last_run"] }) {
  if (!lastRun) {
    return (
      <Typography variant="body2" color="text.secondary">
        Belum ada run yang tercatat.
      </Typography>
    );
  }
  return (
    <Box sx={{ display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
      <Typography variant="body2" color="text.secondary">
        Run terakhir:
      </Typography>
      <StatusDot
        tone={runStatusTone(lastRun.status)}
        label={`${layerLabel(lastRun.layer)} #${lastRun.run_number} · ${runStatusLabel(lastRun.status)}`}
      />
      <Typography variant="caption" color="text.secondary">
        {formatDateTime(lastRun.created_at)}
      </Typography>
    </Box>
  );
}

function KpiSkeleton() {
  return (
    <Paper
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
      {Array.from({ length: 5 }, (_, index) => (
        <Box key={index} sx={{ backgroundColor: "background.paper", px: 2.25, py: 2 }}>
          <Skeleton variant="text" width="45%" height={16} />
          <Skeleton variant="text" width="75%" height={30} />
          <Skeleton variant="text" width="60%" height={14} />
        </Box>
      ))}
    </Paper>
  );
}

function PanelSkeleton({ lines = 4, height }: { lines?: number; height?: number | string }) {
  return (
    <Paper sx={{ p: 2.5, height: height ?? "100%" }}>
      <Skeleton variant="text" width="34%" height={28} />
      <Stack spacing={1.25} sx={{ mt: 2 }}>
        {Array.from({ length: lines }, (_, index) => (
          <Skeleton key={index} variant="rounded" height={index === 0 ? 44 : 24} />
        ))}
      </Stack>
    </Paper>
  );
}

function SummaryPositionSkeleton() {
  return (
    <Box
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "1fr", lg: "minmax(0, 1.35fr) minmax(320px, 0.85fr)" },
        gap: 3,
      }}
    >
      <PanelSkeleton lines={6} height={260} />
      <PanelSkeleton lines={5} height={260} />
    </Box>
  );
}

function SectionState({
  isPending,
  error,
  onRetry,
  errorFallback,
  skeleton,
  children,
}: {
  isPending: boolean;
  error: unknown;
  onRetry: () => void;
  errorFallback: string;
  skeleton: ReactNode;
  children: ReactNode;
}) {
  if (isPending) {
    return <>{skeleton}</>;
  }
  if (error) {
    return <QueryErrorNotice message={errorMessage(error, errorFallback)} onRetry={onRetry} />;
  }
  return <>{children}</>;
}

export function DashboardView({ canDecideApprovals }: { canDecideApprovals: boolean }) {
  const queries = getBrowserQueries();
  const summaryQuery = useQuery(queries.reportsSummary({}));
  const agingQuery = useQuery(queries.reportsAging({}));
  const exceptionsQuery = useQuery(queries.exceptionsList({ limit: 5 }));
  const runsQuery = useQuery(queries.runsList({ limit: 5 }));
  const importsQuery = useQuery(queries.importsList({}));
  const approvalsQuery = useQuery({
    ...queries.approvalsList({ status: "pending", limit: 100 }),
    enabled: canDecideApprovals,
  });

  const retryAll = () => {
    void Promise.all([
      summaryQuery.refetch(),
      agingQuery.refetch(),
      exceptionsQuery.refetch(),
      runsQuery.refetch(),
      importsQuery.refetch(),
      ...(canDecideApprovals ? [approvalsQuery.refetch()] : []),
    ]);
  };

  const allFailed =
    summaryQuery.isError &&
    agingQuery.isError &&
    exceptionsQuery.isError &&
    runsQuery.isError &&
    importsQuery.isError;

  const attentionItems = buildAttentionItems({
    ...(summaryQuery.data ? { summary: summaryQuery.data } : {}),
    ...(agingQuery.data ? { aging: agingQuery.data } : {}),
    ...(runsQuery.data ? { runs: runsQuery.data.data } : {}),
    ...(importsQuery.data ? { imports: importsQuery.data.data } : {}),
    ...(approvalsQuery.data ? { approvals: approvalsQuery.data.data } : {}),
  });

  return (
    <Stack spacing={3}>
      <Box
        component="header"
        sx={{
          display: "flex",
          alignItems: "flex-end",
          justifyContent: "space-between",
          gap: 2,
          flexWrap: "wrap",
        }}
      >
        <Box sx={{ minWidth: 0 }}>
          <Typography
            variant="h2"
            component="h2"
            sx={{
              fontSize: { xs: "1.75rem", md: "2rem" },
              lineHeight: 1.05,
              letterSpacing: "-0.035em",
            }}
          >
            Ringkasan operasional
          </Typography>
          <Typography
            variant="body2"
            color="text.secondary"
            sx={{ mt: 1, maxWidth: "65ch" }}
          >
            Posisi rekonsiliasi seluruh provider dan bank.
          </Typography>
          {summaryQuery.data ? (
            <Box sx={{ mt: 1.25 }}>
              <LastRunNote lastRun={summaryQuery.data.last_run} />
            </Box>
          ) : null}
        </Box>
        <LinkButton href="/exceptions" variant="contained">
          Buka exception
        </LinkButton>
      </Box>

      {allFailed ? (
        <QueryErrorNotice
          message="Dashboard tidak dapat dimuat karena API tidak merespons."
          onRetry={retryAll}
        />
      ) : (
        <>
          <SectionState
            isPending={summaryQuery.isPending}
            error={summaryQuery.error}
            onRetry={retryAll}
            errorFallback="Ringkasan tidak dapat dimuat."
            skeleton={<KpiSkeleton />}
          >
            {summaryQuery.data ? <DashboardKpiStrip summary={summaryQuery.data} /> : null}
          </SectionState>

          <SectionState
            isPending={summaryQuery.isPending}
            error={summaryQuery.error}
            onRetry={retryAll}
            errorFallback="Rincian layer tidak dapat dimuat."
            skeleton={<SummaryPositionSkeleton />}
          >
            {summaryQuery.data ? (
              <Box
                sx={{
                  display: "grid",
                  gridTemplateColumns: {
                    xs: "1fr",
                    lg: "minmax(0, 1.35fr) minmax(320px, 0.85fr)",
                  },
                  gap: 3,
                  alignItems: "stretch",
                }}
              >
                <DashboardLayerCards layers={summaryQuery.data.layers} />
                <DashboardPositionPanel summary={summaryQuery.data} />
              </Box>
            ) : null}
          </SectionState>

          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr", lg: "repeat(2, minmax(0, 1fr))" },
              gap: 3,
              alignItems: "stretch",
            }}
          >
            <SectionState
              isPending={agingQuery.isPending}
              error={agingQuery.error}
              onRetry={retryAll}
              errorFallback="Daftar perhatian tidak dapat dimuat."
              skeleton={<PanelSkeleton lines={5} />}
            >
              <NeedsAttentionPanel items={attentionItems} aging={agingQuery.data} />
            </SectionState>

            <SectionState
              isPending={runsQuery.isPending}
              error={runsQuery.error}
              onRetry={retryAll}
              errorFallback="Status run tidak dapat dimuat."
              skeleton={<PanelSkeleton lines={5} />}
            >
              {runsQuery.data ? <RecentRunsPanel runs={runsQuery.data.data} /> : null}
            </SectionState>
          </Box>

          <SectionState
            isPending={exceptionsQuery.isPending}
            error={exceptionsQuery.error}
            onRetry={retryAll}
            errorFallback="Daftar exception tidak dapat dimuat."
            skeleton={<TableSkeleton rows={5} columns={6} />}
          >
            {exceptionsQuery.data ? (
              <DashboardExceptionsPanel exceptions={exceptionsQuery.data.data} />
            ) : null}
          </SectionState>

          <SectionState
            isPending={importsQuery.isPending}
            error={importsQuery.error}
            onRetry={retryAll}
            errorFallback="Status ingestion tidak dapat dimuat."
            skeleton={<PanelSkeleton lines={4} />}
          >
            {importsQuery.data ? <RecentIngestionPanel imports={importsQuery.data.data} /> : null}
          </SectionState>
        </>
      )}
    </Stack>
  );
}
