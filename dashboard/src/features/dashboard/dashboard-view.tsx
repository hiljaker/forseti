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
import { palette } from "@/theme/tokens";

import { RecentIngestionPanel, RecentRunsPanel } from "./activity-panels";
import { buildAttentionItems } from "./attention";
import { DashboardExceptionsPanel } from "./exceptions-panel";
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

function PositionSkeleton() {
  return (
    <Paper
      sx={{
        p: { xs: 2.5, md: 3.5 },
        backgroundColor: palette.ink,
        borderColor: palette.ink,
        minHeight: 280,
      }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", md: "minmax(0, 1.15fr) minmax(0, 0.85fr)" },
          gap: { xs: 3, md: 6 },
        }}
      >
        <Box>
          <Skeleton variant="text" width="36%" height={20} sx={{ bgcolor: "rgba(247,245,237,0.16)" }} />
          <Skeleton variant="text" width="55%" height={76} sx={{ mt: 2, bgcolor: "rgba(247,245,237,0.16)" }} />
          <Skeleton variant="text" width="80%" height={18} sx={{ mt: 2, bgcolor: "rgba(247,245,237,0.1)" }} />
        </Box>
        <Box>
          <Skeleton variant="text" width="48%" height={18} sx={{ bgcolor: "rgba(247,245,237,0.16)" }} />
          <Skeleton variant="rounded" height={10} sx={{ mt: 1.5, bgcolor: "rgba(247,245,237,0.12)" }} />
          <Skeleton variant="text" width="70%" height={18} sx={{ mt: 2, bgcolor: "rgba(247,245,237,0.1)" }} />
        </Box>
      </Box>
      <Box sx={{ mt: 4, display: "grid", gridTemplateColumns: { xs: "repeat(2, 1fr)", md: "repeat(5, 1fr)" }, gap: 2 }}>
        {Array.from({ length: 5 }, (_, index) => (
          <Skeleton key={index} variant="rounded" height={62} sx={{ bgcolor: "rgba(247,245,237,0.1)" }} />
        ))}
      </Box>
    </Paper>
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
        id="dashboard-header"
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
              fontSize: { xs: "2.25rem", md: "3rem" },
              lineHeight: 1.02,
              letterSpacing: "-0.04em",
            }}
          >
            Ringkasan operasional
          </Typography>
          <Typography
            variant="body2"
            color="text.secondary"
            sx={{ mt: 1, maxWidth: "65ch" }}
          >
            Posisi rekonsiliasi tiga lapis dari seluruh provider dan bank.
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
          <Box id="dashboard-position">
            <SectionState
              isPending={summaryQuery.isPending}
              error={summaryQuery.error}
              onRetry={retryAll}
              errorFallback="Ringkasan tidak dapat dimuat."
              skeleton={<PositionSkeleton />}
            >
              {summaryQuery.data ? <DashboardPositionPanel summary={summaryQuery.data} /> : null}
            </SectionState>
          </Box>

          <SectionState
            isPending={summaryQuery.isPending}
            error={summaryQuery.error}
            onRetry={retryAll}
            errorFallback="Rincian layer tidak dapat dimuat."
            skeleton={<PanelSkeleton lines={6} height={260} />}
          >
            {summaryQuery.data ? <DashboardLayerCards layers={summaryQuery.data.layers} /> : null}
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

          <Box id="dashboard-exceptions">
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
          </Box>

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
