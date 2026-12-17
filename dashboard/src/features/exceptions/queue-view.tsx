"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import LinearProgress from "@mui/material/LinearProgress";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";

import type { ExceptionSummary } from "@/api/client";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { layerLabel, exceptionSeverityLabel, exceptionSeverityTone, exceptionStatusLabel, exceptionStatusTone } from "@/lib/domain/status";
import { formatDateTime } from "@/lib/format/date";
import { formatMinor } from "@/lib/format/money";
import { getBrowserQueries } from "@/lib/query/browser";

import { ExceptionFilterBar } from "./filter-bar";
import {
  buildExceptionQueryString,
  exceptionApiFilters,
  parseExceptionQueueSearchParams,
  sortExceptions,
  type ExceptionQueueQuery,
} from "./filters";

function buildColumns(currentUserId: string): ColumnDef<ExceptionSummary, unknown>[] {
  return [
    {
      id: "exception",
      header: "Exception",
      meta: { width: 260 },
      cell: ({ row }) => (
        <Box>
          <Link href={`/exceptions/${row.original.id}`} className="link-accent">
            {row.original.type}
          </Link>
          <Typography
            variant="caption"
            color="text.secondary"
            className="mono"
            sx={{ display: "block", mt: 0.25 }}
          >
            {row.original.reason_code} · {layerLabel(row.original.layer)}
          </Typography>
        </Box>
      ),
    },
    {
      id: "severity",
      header: "Severity",
      cell: ({ row }) => (
        <StatusDot
          tone={exceptionSeverityTone(row.original.severity)}
          label={exceptionSeverityLabel(row.original.severity)}
        />
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => (
        <StatusDot
          tone={exceptionStatusTone(row.original.status)}
          label={exceptionStatusLabel(row.original.status)}
        />
      ),
    },
    {
      id: "amount",
      header: "Nominal",
      meta: { align: "right", mono: true },
      cell: ({ row }) => formatMinor(row.original.amount_minor, row.original.currency),
    },
    {
      id: "assignee",
      header: "Assignee",
      meta: { mono: true },
      cell: ({ row }) => {
        const assignee = row.original.assignee_id;
        if (!assignee) {
          return <span style={{ color: "var(--mui-palette-text-secondary)" }}>Belum di-assign</span>;
        }
        if (assignee === currentUserId) {
          return "Anda";
        }
        return <span title={assignee}>{assignee.slice(0, 8)}...</span>;
      },
    },
    {
      id: "aging",
      header: "Umur",
      meta: { align: "right" },
      cell: ({ row }) => (
        <Box sx={{ textAlign: "right" }}>
          <Typography variant="body2" sx={{ fontSize: "0.78rem" }}>
            {row.original.aging_days} hari
          </Typography>
          <Typography
            variant="caption"
            sx={{
              color: row.original.is_overdue ? "secondary.main" : "text.secondary",
              fontWeight: row.original.is_overdue ? 600 : 400,
            }}
          >
            {row.original.is_overdue ? "Lewat SLA" : row.original.aging_bucket}
          </Typography>
        </Box>
      ),
    },
    {
      id: "opened",
      header: "Dibuka",
      cell: ({ row }) => (
        <Typography variant="caption" color="text.secondary" noWrap>
          {formatDateTime(row.original.opened_at)}
        </Typography>
      ),
    },
  ];
}

export function ExceptionQueueView({ currentUserId }: { currentUserId: string }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const [cursorHistory, setCursorHistory] = useState<string[]>([]);

  const query = parseExceptionQueueSearchParams(Object.fromEntries(searchParams.entries()));
  const apiFilters = exceptionApiFilters(query, 50);
  const queries = getBrowserQueries();
  const listQuery = useQuery(queries.exceptionsList(apiFilters));
  const columns = useMemo(() => buildColumns(currentUserId), [currentUserId]);

  const rows = listQuery.data ? sortExceptions(listQuery.data.data, query.sort) : [];
  const nextCursor = listQuery.data?.next_cursor ?? null;
  const hasActiveFilters = Boolean(
    query.layer || query.type || query.severity || query.status || query.assignee_id,
  );

  const goTo = (next: ExceptionQueueQuery) => {
    const queryString = buildExceptionQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const handleApply = (next: ExceptionQueueQuery) => {
    setCursorHistory([]);
    goTo(next);
  };

  const handleNext = () => {
    if (!nextCursor) {
      return;
    }
    setCursorHistory((previous) => [...previous, query.cursor ?? ""]);
    goTo({ ...query, cursor: nextCursor });
  };

  const handlePrevious = () => {
    if (cursorHistory.length === 0) {
      return;
    }
    const history = [...cursorHistory];
    const previousCursor = history.pop() ?? "";
    setCursorHistory(history);
    goTo({ ...query, cursor: previousCursor || undefined });
  };

  const resetFilters = () => handleApply({ sort: "newest" });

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
            Queue exception
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
            Filter berdasarkan layer, severity, status, tipe, dan assignee. Analyst hanya
            melihat exception unassigned dan miliknya sendiri.
          </Typography>
        </Box>
      </Box>

      <ExceptionFilterBar
        key={buildExceptionQueryString({ ...query, cursor: undefined })}
        query={query}
        currentUserId={currentUserId}
        onApply={handleApply}
      />

      {listQuery.isFetching && !listQuery.isPending ? (
        <LinearProgress aria-label="Memuat exception" />
      ) : null}

      {listQuery.isPending ? (
        <TableSkeleton rows={8} columns={7} />
      ) : listQuery.isError ? (
        <QueryErrorNotice
          message="Daftar exception tidak dapat dimuat."
          onRetry={() => {
            void listQuery.refetch();
          }}
        />
      ) : (
        <>
          <DataTable
            columns={columns}
            data={rows}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Queue exception"
            minWidth={960}
            emptyState={
              <Stack spacing={1.5} alignItems="center">
                <Typography variant="body2" color="text.secondary">
                  {hasActiveFilters
                    ? "Tidak ada exception yang cocok dengan filter."
                    : "Belum ada exception dalam cakupan Anda."}
                </Typography>
                {hasActiveFilters ? (
                  <Button variant="outlined" size="small" onClick={resetFilters}>
                    Reset filter
                  </Button>
                ) : null}
              </Stack>
            }
          />
          <Box
            sx={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              gap: 2,
              flexWrap: "wrap",
            }}
          >
            <Typography variant="caption" color="text.secondary">
              {rows.length} exception ditampilkan
              {query.sort !== "newest"
                ? " · urutan diterapkan pada halaman ini"
                : nextCursor
                  ? " · masih ada halaman berikutnya"
                  : ""}
            </Typography>
            <Stack direction="row" spacing={1}>
              <Button
                variant="outlined"
                size="small"
                disabled={cursorHistory.length === 0 || listQuery.isFetching}
                onClick={handlePrevious}
              >
                Sebelumnya
              </Button>
              <Button
                variant="outlined"
                size="small"
                disabled={!nextCursor || listQuery.isFetching}
                onClick={handleNext}
              >
                Berikutnya
              </Button>
            </Stack>
          </Box>
        </>
      )}
    </Stack>
  );
}
