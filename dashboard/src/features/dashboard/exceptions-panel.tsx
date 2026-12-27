"use client";

import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";
import type { ColumnDef } from "@tanstack/react-table";
import Link from "next/link";

import type { ExceptionSummary } from "@/api/client";
import { DataTable } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import {
  exceptionSeverityLabel,
  exceptionSeverityTone,
  exceptionStatusLabel,
  exceptionStatusTone,
  layerLabel,
} from "@/lib/domain/status";
import { formatDate } from "@/lib/format/date";
import { formatMinor } from "@/lib/format/money";
import { palette } from "@/theme/tokens";

const columns: ColumnDef<ExceptionSummary, unknown>[] = [
  {
    id: "exception",
    header: "Exception",
    meta: { width: 240 },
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
    id: "aging",
    header: "Umur",
    meta: { align: "right" },
    cell: ({ row }) => (
      <Box sx={{ textAlign: "right" }}>
        <Typography variant="body2" sx={{ fontSize: "0.9375rem" }}>
          {row.original.aging_days} hari
        </Typography>
        <Typography
          variant="caption"
          sx={{
            color: row.original.is_overdue ? palette.danger : "text.secondary",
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
        {formatDate(row.original.opened_at)}
      </Typography>
    ),
  },
];

export function DashboardExceptionsPanel({ exceptions }: { exceptions: ExceptionSummary[] }) {
  return (
    <Box component="section" aria-label="Exception terbaru">
      <Box
        sx={{
          display: "flex",
          alignItems: "baseline",
          justifyContent: "space-between",
          gap: 2,
          mb: 1.5,
        }}
      >
        <Typography variant="h3" component="h2">
          Exception terbaru
        </Typography>
        <Link href="/exceptions" className="link-accent" style={{ fontSize: "0.875rem" }}>
          Lihat semua
        </Link>
      </Box>
      <DataTable
        columns={columns}
        data={exceptions}
        getRowId={(row) => row.id}
        dense
        ariaLabel="Exception terbaru"
        minWidth={760}
        emptyState={
          <Typography variant="body2" color="text.secondary">
            Belum ada exception dalam cakupan Anda.
          </Typography>
        }
      />
    </Box>
  );
}
