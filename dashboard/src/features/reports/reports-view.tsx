"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import LinearProgress from "@mui/material/LinearProgress";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Tab from "@mui/material/Tab";
import Tabs from "@mui/material/Tabs";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useQuery } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import type {
  BankStatusReport,
  ExceptionAgingReport,
  Period,
  ProviderAccount,
  SettlementVarianceReport,
} from "@/api/client";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { MiniBarChart } from "@/components/data/mini-bar-chart";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { layerLabel } from "@/lib/domain/status";
import { formatDate, formatDateRange } from "@/lib/format/date";
import { formatCount, formatMinor, formatPercent, formatSignedMinor } from "@/lib/format/money";
import { getBrowserQueries } from "@/lib/query/browser";
import { ledgerPalette } from "@/theme/tokens";

import {
  buildReportsQueryString,
  parseReportsSearchParams,
  reportExportHref,
  reportLayerValues,
  reportSections,
  reportsApiFilters,
  type ReportsQuery,
  type ReportSection,
} from "./filters";

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <Box sx={{ backgroundColor: "background.paper", px: 2.25, py: 1.75 }}>
      <Typography
        sx={{
          fontSize: "0.68rem",
          fontWeight: 600,
          letterSpacing: "0.03em",
          textTransform: "uppercase",
          color: "text.secondary",
        }}
      >
        {label}
      </Typography>
      <Typography
        sx={{
          mt: 0.5,
          fontFamily: "var(--font-plex-mono)",
          fontSize: "1.05rem",
          fontWeight: 600,
          fontVariantNumeric: "tabular-nums",
        }}
      >
        {value}
      </Typography>
    </Box>
  );
}

function AgingSection({ report }: { report: ExceptionAgingReport }) {
  const bucketColors: Record<string, string> = {
    "0-1d": ledgerPalette.green,
    "1-3d": ledgerPalette.slate,
    "3-7d": ledgerPalette.ochre,
    ">7d": ledgerPalette.rust,
  };
  return (
    <Stack spacing={2}>
      <Paper
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", md: "repeat(3, minmax(0, 1fr))" },
          gap: "1px",
          backgroundColor: "divider",
          overflow: "hidden",
        }}
      >
        <Box sx={{ backgroundColor: "background.paper", p: 2.25 }}>
          <Typography variant="h3" component="h3">
            Aging bucket
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 1.5 }}>
            {formatCount(report.total)} exception open per {formatDate(report.as_of)}
          </Typography>
          <MiniBarChart
            title="Jumlah per bucket"
            items={report.buckets.map((bucket) => ({
              label: bucket.bucket,
              value: bucket.count,
              color: bucketColors[bucket.bucket] ?? ledgerPalette.slate,
            }))}
          />
        </Box>
        <Box sx={{ backgroundColor: "background.paper", p: 2.25 }}>
          <Typography variant="h3" component="h3">
            Severity
          </Typography>
          <Stack spacing={1} sx={{ mt: 1.5 }}>
            {report.by_severity.map((item) => (
              <Box
                key={item.severity}
                sx={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}
              >
                <StatusDot
                  tone={
                    item.severity === "critical"
                      ? "danger"
                      : item.severity === "high"
                        ? "warning"
                        : item.severity === "medium"
                          ? "info"
                          : "neutral"
                  }
                  label={item.severity}
                />
                <Typography className="mono" sx={{ fontSize: "0.8rem" }}>
                  {formatCount(item.count)}
                </Typography>
              </Box>
            ))}
          </Stack>
        </Box>
        <Box sx={{ backgroundColor: "background.paper", p: 2.25 }}>
          <Typography variant="h3" component="h3">
            Layer
          </Typography>
          <Stack spacing={1} sx={{ mt: 1.5 }}>
            {report.by_layer.map((item) => (
              <Box
                key={item.layer}
                sx={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}
              >
                <Typography variant="body2">{layerLabel(item.layer)}</Typography>
                <Typography className="mono" sx={{ fontSize: "0.8rem" }}>
                  {formatCount(item.count)}
                </Typography>
              </Box>
            ))}
          </Stack>
        </Box>
      </Paper>
    </Stack>
  );
}

function SettlementVarianceSection({ report }: { report: SettlementVarianceReport }) {
  const columns: ColumnDef<SettlementVarianceReport["batches"][number], unknown>[] = [
    {
      id: "batch",
      header: "Batch",
      meta: { width: 220 },
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.78rem", fontWeight: 600 }}>
            {row.original.batch_ref || row.original.batch_id.slice(0, 8)}
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {formatDateRange(row.original.period_start, row.original.period_end)}
          </Typography>
        </Box>
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => row.original.status,
    },
    {
      id: "gross",
      header: "Gross",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.gross_minor, row.original.currency),
    },
    {
      id: "fee",
      header: "Fee",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.fee_minor, row.original.currency),
    },
    {
      id: "tax",
      header: "Tax",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.tax_minor, row.original.currency),
    },
    {
      id: "net",
      header: "Net",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.net_minor, row.original.currency),
    },
    {
      id: "expected",
      header: "Expected fee",
      meta: { align: "right", mono: true },
      cell: ({ row }) =>
        row.original.expected_fee_minor !== null && row.original.expected_fee_minor !== undefined
          ? formatMinor(row.original.expected_fee_minor, row.original.currency)
          : "-",
    },
    {
      id: "actual",
      header: "Actual fee",
      meta: { align: "right", mono: true },
      cell: ({ row }) =>
        row.original.actual_fee_minor !== null && row.original.actual_fee_minor !== undefined
          ? formatMinor(row.original.actual_fee_minor, row.original.currency)
          : "-",
    },
    {
      id: "variance",
      header: "Variance",
      meta: { align: "right", mono: true },
      cell: ({ row }) => (
        <span
          style={{
            color:
              row.original.variance_minor !== 0 ? ledgerPalette.rust : "inherit",
            fontWeight: row.original.variance_minor !== 0 ? 600 : 400,
          }}
        >
          {formatSignedMinor(row.original.variance_minor, row.original.currency)}
        </span>
      ),
    },
  ];

  return (
    <Stack spacing={2}>
      <Paper
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" },
          gap: "1px",
          backgroundColor: "divider",
          overflow: "hidden",
        }}
      >
        <Fact label="Total batch" value={formatCount(report.total_batches)} />
        <Fact
          label="Total variance fee"
          value={formatSignedMinor(report.total_variance_minor)}
        />
      </Paper>
      <DataTable
        columns={columns}
        data={report.batches}
        getRowId={(row) => row.batch_id}
        dense
        ariaLabel="Settlement variance"
        minWidth={1080}
        emptyState={
          <Typography variant="body2" color="text.secondary">
            Belum ada batch dengan evidence variance fee.
          </Typography>
        }
      />
    </Stack>
  );
}

function BankStatusSection({ report }: { report: BankStatusReport }) {
  const columns: ColumnDef<BankStatusReport["bank_accounts"][number], unknown>[] = [
    {
      id: "account",
      header: "Bank account",
      meta: { width: 220 },
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.8rem", fontWeight: 600 }}>
            {row.original.bank_name}
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {row.original.currency} · {row.original.bank_account_id.slice(0, 8)}...
          </Typography>
        </Box>
      ),
    },
    {
      id: "credit",
      header: "Bank credit",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.bank_credit_minor, row.original.currency),
    },
    {
      id: "fee",
      header: "Fee",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.bank_fee_minor, row.original.currency),
    },
    {
      id: "return",
      header: "Return",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.bank_return_minor, row.original.currency),
    },
    {
      id: "net",
      header: "Net bank credit",
      meta: { align: "right", mono: true },
      cell: ({ row }) =>
        formatMinor(row.original.net_bank_credit_minor, row.original.currency),
    },
    {
      id: "matched",
      header: "Matched",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.matched_minor, row.original.currency),
    },
    {
      id: "awaiting",
      header: "Awaiting",
      meta: { align: "right", mono: true },
      cell: ({ row }) => (
        <span
          style={{
            color: row.original.awaiting_minor > 0 ? ledgerPalette.rust : "inherit",
            fontWeight: row.original.awaiting_minor > 0 ? 600 : 400,
          }}
        >
          {formatMinor(row.original.awaiting_minor, row.original.currency)}
        </span>
      ),
    },
  ];

  return (
    <Stack spacing={2}>
      <Paper
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "repeat(2, minmax(0, 1fr))", md: "repeat(4, minmax(0, 1fr))" },
          gap: "1px",
          backgroundColor: "divider",
          overflow: "hidden",
        }}
      >
        <Fact label="Net bank credit" value={formatMinor(report.totals.net_bank_credit_minor)} />
        <Fact label="Bank credit" value={formatMinor(report.totals.bank_credit_minor)} />
        <Fact label="Matched" value={formatMinor(report.totals.matched_minor)} />
        <Fact label="Awaiting" value={formatMinor(report.totals.awaiting_minor)} />
      </Paper>
      <DataTable
        columns={columns}
        data={report.bank_accounts}
        getRowId={(row) => row.bank_account_id}
        dense
        ariaLabel="Bank status"
        minWidth={980}
        emptyState={
          <Typography variant="body2" color="text.secondary">
            Belum ada data bank untuk filter ini.
          </Typography>
        }
      />
    </Stack>
  );
}

export function ReportsView() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const query = parseReportsSearchParams(Object.fromEntries(searchParams.entries()));
  const apiFilters = reportsApiFilters(query);
  const queries = getBrowserQueries();
  const periodsQuery = useQuery(queries.periodsList({ limit: 200 }));
  const providerAccountsQuery = useQuery(queries.providerAccounts());
  const periods: Period[] = periodsQuery.data?.data ?? [];
  const providerAccounts: ProviderAccount[] = providerAccountsQuery.data?.data ?? [];

  const agingQuery = useQuery(queries.reportsAging(apiFilters));
  const varianceQuery = useQuery(queries.reportsSettlementVariance(apiFilters));
  const bankQuery = useQuery(queries.reportsBankStatus(apiFilters));

  const goTo = (next: ReportsQuery) => {
    const queryString = buildReportsQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const activeQuery =
    query.section === "aging"
      ? agingQuery
      : query.section === "settlement-variance"
        ? varianceQuery
        : bankQuery;

  const exportType =
    query.section === "aging"
      ? "exception-aging"
      : query.section === "settlement-variance"
        ? "settlement-variance"
        : "bank-status";

  const handleExport = () => {
    window.location.assign(reportExportHref(exportType, apiFilters));
  };

  return (
    <Stack spacing={2.5}>
      <Box
        component="header"
        sx={{
          display: "flex",
          alignItems: "flex-start",
          justifyContent: "space-between",
          gap: 2,
          flexWrap: "wrap",
        }}
      >
        <Box>
          <Typography variant="h2" component="h2">
            Reports
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
            Exception aging, settlement variance, dan bank status dengan filter periode,
            provider, dan layer.
          </Typography>
        </Box>
        <Button
          variant="outlined"
          size="small"
          onClick={handleExport}
          disabled={activeQuery.isPending || activeQuery.isError}
        >
          Export CSV
        </Button>
      </Box>

      <Paper sx={{ px: 2, pt: 0.5 }}>
        <Tabs
          value={query.section}
          onChange={(_, value: ReportSection) => goTo({ ...query, section: value })}
          aria-label="Bagian laporan"
          variant="scrollable"
          scrollButtons="auto"
        >
          {reportSections.map((section) => (
            <Tab key={section.value} value={section.value} label={section.label} />
          ))}
        </Tabs>
      </Paper>

      <Paper component="section" aria-label="Filter laporan" sx={{ p: 2 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", sm: "repeat(3, minmax(0, 220px)) auto" },
            gap: 1.5,
            alignItems: "center",
          }}
        >
          <TextField
            select
            label="Periode"
            value={query.period_id ?? ""}
            onChange={(event) =>
              goTo({ ...query, period_id: event.target.value || undefined })
            }
            fullWidth
          >
            <MenuItem value="">Semua periode</MenuItem>
            {periods.map((period) => (
              <MenuItem key={period.id} value={period.id}>
                {formatDateRange(period.start_date, period.end_date)}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            label="Provider account"
            value={query.provider_account_id ?? ""}
            onChange={(event) =>
              goTo({ ...query, provider_account_id: event.target.value || undefined })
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
            label="Layer"
            value={query.layer ?? ""}
            onChange={(event) => {
              const value = event.target.value;
              goTo({
                ...query,
                layer: reportLayerValues.find((item) => item === value),
              });
            }}
            fullWidth
          >
            <MenuItem value="">Semua layer</MenuItem>
            {reportLayerValues.map((value) => (
              <MenuItem key={value} value={value}>
                {layerLabel(value)}
              </MenuItem>
            ))}
          </TextField>
          <Box>
            <Button
              variant="text"
              size="small"
              disabled={!query.period_id && !query.provider_account_id && !query.layer}
              onClick={() =>
                goTo({ section: query.section, layer: undefined, period_id: undefined, provider_account_id: undefined })
              }
            >
              Reset
            </Button>
          </Box>
        </Box>
      </Paper>

      {activeQuery.isFetching && !activeQuery.isPending ? (
        <LinearProgress aria-label="Memuat laporan" />
      ) : null}

      {activeQuery.isPending ? (
        <TableSkeleton rows={5} columns={6} />
      ) : activeQuery.isError ? (
        <QueryErrorNotice
          message="Laporan tidak dapat dimuat."
          onRetry={() => {
            void activeQuery.refetch();
          }}
        />
      ) : query.section === "aging" && agingQuery.data ? (
        <AgingSection report={agingQuery.data} />
      ) : query.section === "settlement-variance" && varianceQuery.data ? (
        <SettlementVarianceSection report={varianceQuery.data} />
      ) : query.section === "bank-status" && bankQuery.data ? (
        <BankStatusSection report={bankQuery.data} />
      ) : null}

      {query.section === "aging" && agingQuery.data ? (
        <Typography variant="caption" color="text.secondary">
          Total {formatCount(agingQuery.data.total)} exception open. Layer & severity
          mengikuti filter aktif.
        </Typography>
      ) : null}
      {query.section === "settlement-variance" && varianceQuery.data ? (
        <Typography variant="caption" color="text.secondary">
          Total variance {formatSignedMinor(varianceQuery.data.total_variance_minor)} dari{" "}
          {formatCount(varianceQuery.data.total_batches)} batch.
        </Typography>
      ) : null}
      {query.section === "bank-status" && bankQuery.data ? (
        <Typography variant="caption" color="text.secondary">
          {formatCount(bankQuery.data.bank_accounts.length)} bank account · awaiting{" "}
          {formatPercent(
            bankQuery.data.totals.bank_credit_minor > 0
              ? (bankQuery.data.totals.awaiting_minor / bankQuery.data.totals.bank_credit_minor) * 100
              : 0,
          )}{" "}
          dari bank credit.
        </Typography>
      ) : null}
    </Stack>
  );
}
