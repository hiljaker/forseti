"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import LinearProgress from "@mui/material/LinearProgress";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";

import type { AuditEvent } from "@/api/client";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { formatDateTime } from "@/lib/format/date";
import { getBrowserQueries } from "@/lib/query/browser";

import { AuditFilterBar } from "./audit-filter-bar";
import {
  auditApiFilters,
  buildAuditQueryString,
  hasAuditFilters,
  parseAuditSearchParams,
  type AuditQueueQuery,
} from "./filters";

function buildColumns(): ColumnDef<AuditEvent, unknown>[] {
  return [
    {
      id: "created",
      header: "Waktu",
      meta: { width: 150 },
      cell: ({ row }) => (
        <Typography variant="caption" color="text.secondary" noWrap>
          {formatDateTime(row.original.created_at)}
        </Typography>
      ),
    },
    {
      id: "action",
      header: "Action",
      meta: { mono: true, width: 180 },
      cell: ({ row }) => row.original.action,
    },
    {
      id: "entity",
      header: "Entity",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.9375rem" }}>{row.original.entity_type}</Typography>
          <Typography
            variant="caption"
            color="text.secondary"
            className="mono"
            sx={{ display: "block" }}
            title={row.original.entity_id}
          >
            {row.original.entity_id}
          </Typography>
        </Box>
      ),
    },
    {
      id: "actor",
      header: "Actor",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.9375rem" }}>{row.original.actor_type}</Typography>
          {row.original.actor_id ? (
            <Typography
              variant="caption"
              color="text.secondary"
              className="mono"
              title={row.original.actor_id}
            >
              {row.original.actor_id.slice(0, 8)}...
            </Typography>
          ) : null}
        </Box>
      ),
    },
    {
      id: "reason",
      header: "Alasan",
      cell: ({ row }) => (
        <Typography variant="body2" color="text.secondary">
          {row.original.reason || "-"}
        </Typography>
      ),
    },
    {
      id: "request",
      header: "Request",
      meta: { mono: true },
      cell: ({ row }) => (
        <span title={row.original.request_id ?? ""}>
          {row.original.request_id ? `${row.original.request_id.slice(0, 14)}...` : "-"}
        </span>
      ),
    },
  ];
}

export function AuditView() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const [cursorHistory, setCursorHistory] = useState<string[]>([]);
  const query = parseAuditSearchParams(Object.fromEntries(searchParams.entries()));
  const queries = getBrowserQueries();
  const auditQuery = useQuery(queries.auditList(auditApiFilters(query)));
  const columns = useMemo(() => buildColumns(), []);

  const events = auditQuery.data?.data ?? [];
  const nextCursor = auditQuery.data?.next_cursor ?? null;

  const goTo = (next: AuditQueueQuery) => {
    const queryString = buildAuditQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const handleApply = (next: AuditQueueQuery) => {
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

  return (
    <Stack spacing={2.5}>
      <Box component="header">
        <Typography variant="h2" component="h2">
          Audit trail
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
          Audit event immutable, scoped ke organisasi. Filter berdasarkan entity, actor,
          action, dan tanggal.
        </Typography>
      </Box>

      <AuditFilterBar
        key={buildAuditQueryString({ ...query, cursor: undefined })}
        query={query}
        onApply={handleApply}
      />

      {auditQuery.isFetching && !auditQuery.isPending ? (
        <LinearProgress aria-label="Memuat audit" />
      ) : null}

      {auditQuery.isPending ? (
        <TableSkeleton rows={7} columns={6} />
      ) : auditQuery.isError ? (
        <QueryErrorNotice
          message="Audit event tidak dapat dimuat."
          onRetry={() => {
            void auditQuery.refetch();
          }}
        />
      ) : (
        <>
          <DataTable
            columns={columns}
            data={events}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Audit event"
            minWidth={980}
            emptyState={
              <Typography variant="body2" color="text.secondary">
                {hasAuditFilters(query)
                  ? "Tidak ada audit event yang cocok dengan filter."
                  : "Belum ada audit event."}
              </Typography>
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
              {events.length} audit event ditampilkan
              {nextCursor ? " · masih ada halaman berikutnya" : ""}
            </Typography>
            <Stack direction="row" spacing={1}>
              <Button
                variant="outlined"
                size="small"
                disabled={cursorHistory.length === 0 || auditQuery.isFetching}
                onClick={handlePrevious}
              >
                Sebelumnya
              </Button>
              <Button
                variant="outlined"
                size="small"
                disabled={!nextCursor || auditQuery.isFetching}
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
