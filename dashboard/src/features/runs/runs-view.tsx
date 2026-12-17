"use client";

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import LinearProgress from "@mui/material/LinearProgress";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState, type ReactNode } from "react";

import type { BankAccount, Period, ProviderAccount, ReconciliationRun } from "@/api/client";
import { getBrowserApi } from "@/api/browser";
import { normalizeApiError } from "@/api/http";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import {
  layerLabel,
  runStatusLabel,
  runStatusTone,
} from "@/lib/domain/status";
import { formatDateRange, formatDateTime, formatDuration } from "@/lib/format/date";
import { formatCount, formatMinor, formatPercent } from "@/lib/format/money";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";

import {
  buildRunsQueryString,
  parseRunsSearchParams,
  runStatusValues,
  runsApiFilters,
  type RunsQueueQuery,
} from "./filters";
import { RunCreateForm } from "./run-create-form";

function runsHref(query: RunsQueueQuery): string {
  const queryString = buildRunsQueryString(query);
  return queryString ? `/runs?${queryString}` : "/runs";
}

function Fact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>
        {label}
      </Typography>
      <Typography component="div" sx={{ mt: 0.25, fontSize: "0.78rem", fontWeight: 500 }}>
        {value}
      </Typography>
    </Box>
  );
}

function RunSummarySection({ runId, closeHref }: { runId: string; closeHref: string }) {
  const queries = getBrowserQueries();
  const summaryQuery = useQuery(queries.runSummary(runId));

  if (summaryQuery.isPending) {
    return (
      <Paper sx={{ p: 2.5 }}>
        <Skeleton variant="text" width="30%" height={28} />
        <Skeleton variant="rounded" height={100} sx={{ mt: 1.5 }} />
      </Paper>
    );
  }
  if (summaryQuery.isError) {
    return (
      <QueryErrorNotice
        message="Ringkasan run tidak dapat dimuat."
        onRetry={() => {
          void summaryQuery.refetch();
        }}
      />
    );
  }
  const summary = summaryQuery.data;

  return (
    <Paper component="section" aria-label="Ringkasan run" sx={{ p: 2.5 }}>
      <Box
        sx={{
          display: "flex",
          alignItems: "baseline",
          justifyContent: "space-between",
          gap: 2,
          flexWrap: "wrap",
        }}
      >
        <Box>
          <Typography variant="h3" component="h2">
            Ringkasan run
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {summary.run_id}
          </Typography>
        </Box>
        <Link href={closeHref} className="link-accent" style={{ fontSize: "0.78rem" }}>
          Tutup ringkasan
        </Link>
      </Box>
      <Box
        sx={{
          mt: 2,
          display: "grid",
          gridTemplateColumns: { xs: "repeat(2, minmax(0, 1fr))", md: "repeat(4, minmax(0, 1fr))" },
          gap: 2,
        }}
      >
        <Fact label="Expected total" value={formatMinor(summary.expected_total_minor)} />
        <Fact label="Allocated" value={formatMinor(summary.allocated_minor)} />
        <Fact label="Match rate" value={formatPercent(summary.match_rate)} />
        <Fact label="Exception" value={formatCount(summary.exception_count)} />
        <Fact label="Allocation" value={formatCount(summary.allocation_count)} />
        <Fact
          label="Matched expected"
          value={formatCount(summary.matched_expected_count)}
        />
        <Fact label="Matched group" value={formatCount(summary.matched_group_count)} />
        <Fact label="Candidate" value={formatCount(summary.candidate_count)} />
        <Fact label="Bank match" value={formatCount(summary.bank_match_count)} />
      </Box>
    </Paper>
  );
}

function buildRunColumns(
  canWrite: boolean,
  selectedRunId: string | undefined,
  onSelectHref: (runId: string) => string,
  onRerun: (run: ReconciliationRun) => void,
  rerunningId: string | null,
): ColumnDef<ReconciliationRun, unknown>[] {
  return [
    {
      id: "run",
      header: "Run",
      meta: { width: 250 },
      cell: ({ row }) => (
        <Box>
          <Link href={onSelectHref(row.original.id)} className="link-accent">
            {layerLabel(row.original.layer)} #{row.original.run_number}
          </Link>
          <Typography variant="caption" color="text.secondary" sx={{ display: "block", mt: 0.25 }}>
            {formatDateRange(row.original.range_from, row.original.range_to)}
          </Typography>
          <Typography
            variant="caption"
            color="text.secondary"
            className="mono"
            sx={{ display: "block" }}
          >
            {row.original.id.slice(0, 8)}... · rule {row.original.rule_set_hash.slice(0, 8)}
          </Typography>
        </Box>
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => (
        <Box>
          <StatusDot
            tone={runStatusTone(row.original.status)}
            label={runStatusLabel(row.original.status)}
          />
          {row.original.error_message ? (
            <Typography variant="caption" color="secondary.main" sx={{ display: "block", mt: 0.25 }}>
              {row.original.error_message}
            </Typography>
          ) : null}
        </Box>
      ),
    },
    {
      id: "expected",
      header: "Expected",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.expected_total_minor),
    },
    {
      id: "exceptions",
      header: "Exception",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatCount(row.original.exception_count),
    },
    {
      id: "duration",
      header: "Durasi",
      meta: { align: "right" },
      cell: ({ row }) => (
        <Typography variant="caption" color="text.secondary" noWrap>
          {formatDuration(row.original.started_at, row.original.finished_at)}
        </Typography>
      ),
    },
    {
      id: "created",
      header: "Dibuat",
      cell: ({ row }) => (
        <Typography variant="caption" color="text.secondary" noWrap>
          {formatDateTime(row.original.created_at)}
        </Typography>
      ),
    },
    {
      id: "actions",
      header: "Aksi",
      cell: ({ row }) => (
        <Stack direction="row" spacing={1} alignItems="center">
          <Link
            href={onSelectHref(row.original.id)}
            className="link-accent"
            style={{ fontSize: "0.78rem", whiteSpace: "nowrap" }}
          >
            {selectedRunId === row.original.id ? "Sedang dibuka" : "Ringkasan"}
          </Link>
          {canWrite && (row.original.status === "completed" || row.original.status === "failed") ? (
            <Button
              variant="outlined"
              size="small"
              loading={rerunningId === row.original.id}
              disabled={rerunningId !== null}
              onClick={() => onRerun(row.original)}
              sx={{ minHeight: 28, px: 1.25, fontSize: "0.74rem" }}
            >
              Rerun
            </Button>
          ) : null}
        </Stack>
      ),
    },
  ];
}

export function RunsView({ canWrite }: { canWrite: boolean }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [rerunningId, setRerunningId] = useState<string | null>(null);
  const query = parseRunsSearchParams(Object.fromEntries(searchParams.entries()));
  const queries = getBrowserQueries();
  const runsQuery = useQuery(queries.runsList(runsApiFilters(query)));
  const providerAccountsQuery = useQuery(queries.providerAccounts());
  const bankAccountsQuery = useQuery(queries.bankAccounts());
  const periodsQuery = useQuery(queries.periodsList({ limit: 200 }));

  const providerAccounts: ProviderAccount[] = providerAccountsQuery.data?.data ?? [];
  const bankAccounts: BankAccount[] = bankAccountsQuery.data?.data ?? [];
  const periods: Period[] = periodsQuery.data?.data ?? [];
  const runs = runsQuery.data?.data ?? [];

  const goTo = (next: RunsQueueQuery) => {
    const queryString = buildRunsQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const selectHref = (runId: string) => runsHref({ ...query, run_id: runId });

  const handleRerun = async (run: ReconciliationRun) => {
    setRerunningId(run.id);
    try {
      const result = await getBrowserApi().runs.rerun(run.id);
      notify(`Rerun dibuat sebagai run #${result.run_number}.`, "success");
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: queryKeys.runs.all() }),
        queryClient.invalidateQueries({ queryKey: queryKeys.reports.all() }),
      ]);
      goTo({ ...query, run_id: result.run_id });
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setRerunningId(null);
    }
  };

  const columns = buildRunColumns(
    canWrite,
    query.run_id,
    selectHref,
    (run) => {
      void handleRerun(run);
    },
    rerunningId,
  );

  return (
    <Stack spacing={2.5}>
      <Box component="header">
        <Typography variant="h2" component="h2">
          Reconciliation runs
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
          Riwayat run per provider account dan layer, termasuk rule version dan input snapshot.
        </Typography>
      </Box>

      {!canWrite ? (
        <Alert severity="info" variant="outlined">
          Admin memiliki akses baca saja. Trigger dan rerun dilakukan analyst atau supervisor.
        </Alert>
      ) : null}

      {canWrite ? (
        <RunCreateForm
          providerAccounts={providerAccounts}
          bankAccounts={bankAccounts}
          periods={periods}
          onCreated={(runId) => {
            void queryClient.invalidateQueries({ queryKey: queryKeys.runs.all() });
            void queryClient.invalidateQueries({ queryKey: queryKeys.reports.all() });
            goTo({ ...query, run_id: runId });
          }}
        />
      ) : null}

      <Paper component="section" aria-label="Filter runs" sx={{ p: 2 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 240px)) auto" },
            gap: 1.5,
            alignItems: "center",
          }}
        >
          <TextField
            select
            label="Provider account"
            value={query.provider_account_id ?? ""}
            onChange={(event) =>
              goTo({
                ...query,
                provider_account_id: event.target.value || undefined,
                run_id: query.run_id,
              })
            }
            fullWidth
          >
            <MenuItem value="">Semua provider</MenuItem>
            {providerAccounts.map((account) => (
              <MenuItem key={account.id} value={account.id}>
                {account.name}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            label="Status"
            value={query.status ?? ""}
            onChange={(event) => {
              const value = event.target.value;
              goTo({
                ...query,
                status: runStatusValues.find((item) => item === value),
                run_id: undefined,
              });
            }}
            fullWidth
          >
            <MenuItem value="">Semua status</MenuItem>
            {runStatusValues.map((value) => (
              <MenuItem key={value} value={value}>
                {runStatusLabel(value)}
              </MenuItem>
            ))}
          </TextField>
          <Box>
            <Button
              variant="text"
              size="small"
              disabled={!query.provider_account_id && !query.status && !query.run_id}
              onClick={() => goTo({})}
            >
              Reset
            </Button>
          </Box>
        </Box>
      </Paper>

      {runsQuery.isFetching && !runsQuery.isPending ? (
        <LinearProgress aria-label="Memuat runs" />
      ) : null}

      {runsQuery.isPending ? (
        <TableSkeleton rows={5} columns={7} />
      ) : runsQuery.isError ? (
        <QueryErrorNotice
          message="Daftar run tidak dapat dimuat."
          onRetry={() => {
            void runsQuery.refetch();
          }}
        />
      ) : (
        <DataTable
          columns={columns}
          data={runs}
          getRowId={(row) => row.id}
          dense
          ariaLabel="Daftar reconciliation run"
          minWidth={980}
          emptyState={
            <Typography variant="body2" color="text.secondary">
              {query.provider_account_id || query.status
                ? "Tidak ada run yang cocok dengan filter."
                : "Belum ada reconciliation run."}
            </Typography>
          }
        />
      )}

      {query.run_id ? (
        <RunSummarySection
          runId={query.run_id}
          closeHref={runsHref({ ...query, run_id: undefined })}
        />
      ) : null}
    </Stack>
  );
}
