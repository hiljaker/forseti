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
import type { ReactNode } from "react";

import type { BankAccount, ImportBatch, ImportRowError, ProviderAccount } from "@/api/client";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import {
  importSourceLabel,
  importStatusLabel,
  importStatusTone,
} from "@/lib/domain/status";
import { formatDateTime } from "@/lib/format/date";
import { formatCount } from "@/lib/format/money";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { fontFamilies } from "@/theme/tokens";

import {
  buildIngestionQueryString,
  ingestionApiFilters,
  ingestionSourceValues,
  ingestionStatusValues,
  parseIngestionSearchParams,
  type IngestionQueueQuery,
} from "./filters";
import { ImportUploadForm } from "./upload-form";

const inProgressStatuses = new Set(["received", "parsing", "validating"]);

function ingestionHref(query: IngestionQueueQuery): string {
  const queryString = buildIngestionQueryString(query);
  return queryString ? `/ingestion?${queryString}` : "/ingestion";
}

function buildImportColumns(
  query: IngestionQueueQuery,
  selectedImportId: string | undefined,
  onSelectHref: (importId: string) => string,
): ColumnDef<ImportBatch, unknown>[] {
  return [
    {
      id: "filename",
      header: "File",
      meta: { width: 260 },
      cell: ({ row }) => (
        <Box>
          <Link href={onSelectHref(row.original.id)} className="link-accent">
            {row.original.filename}
          </Link>
          <Typography
            variant="caption"
            color="text.secondary"
            className="mono"
            sx={{ display: "block", mt: 0.25 }}
          >
            {row.original.id}
          </Typography>
        </Box>
      ),
    },
    {
      id: "source",
      header: "Source",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.78rem" }}>
            {importSourceLabel(row.original.source_type)}
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {(row.original.provider_account_id ?? row.original.bank_account_id ?? "-").slice(0, 8)}
            ...
          </Typography>
        </Box>
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => (
        <StatusDot
          tone={importStatusTone(row.original.status)}
          label={importStatusLabel(row.original.status)}
        />
      ),
    },
    {
      id: "rows",
      header: "Baris",
      meta: { align: "right" },
      cell: ({ row }) => (
        <Box sx={{ textAlign: "right" }}>
          <Typography className="mono" sx={{ fontSize: "0.76rem" }}>
            {formatCount(row.original.valid_rows)}/{formatCount(row.original.total_rows)}
          </Typography>
          <Typography
            variant="caption"
            sx={{
              color: row.original.invalid_rows > 0 ? "secondary.main" : "text.secondary",
              fontWeight: row.original.invalid_rows > 0 ? 600 : 400,
            }}
          >
            {formatCount(row.original.invalid_rows)} error
          </Typography>
        </Box>
      ),
    },
    {
      id: "received",
      header: "Diterima",
      cell: ({ row }) => (
        <Typography variant="caption" color="text.secondary" noWrap>
          {formatDateTime(row.original.received_at)}
        </Typography>
      ),
    },
    {
      id: "action",
      header: "Aksi",
      cell: ({ row }) => (
        <Link
          href={onSelectHref(row.original.id)}
          className="link-accent"
          style={{ fontSize: "0.78rem", whiteSpace: "nowrap" }}
        >
          {selectedImportId === row.original.id ? "Sedang dibuka" : "Lihat detail"}
        </Link>
      ),
    },
  ];
}

function Fact({ label, value }: { label: string; value: ReactNode }) {
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>
        {label}
      </Typography>
      <Typography
        component="div"
        sx={{ mt: 0.25, fontSize: "0.78rem", wordBreak: "break-word", fontWeight: 500 }}
      >
        {value}
      </Typography>
    </Box>
  );
}

function buildErrorColumns(): ColumnDef<ImportRowError, unknown>[] {
  return [
    {
      id: "row",
      header: "Baris",
      meta: { align: "right", mono: true, width: 80 },
      cell: ({ row }) => row.original.row_number,
    },
    {
      id: "field",
      header: "Field",
      meta: { mono: true, width: 140 },
      cell: ({ row }) => row.original.field,
    },
    {
      id: "code",
      header: "Error code",
      meta: { mono: true, width: 190 },
      cell: ({ row }) => row.original.error_code,
    },
    {
      id: "message",
      header: "Pesan",
      cell: ({ row }) => row.original.error_message,
    },
    {
      id: "raw",
      header: "Raw value",
      meta: { mono: true, width: 160 },
      cell: ({ row }) => (
        <span title={row.original.raw_value}>
          {row.original.raw_value.length > 40
            ? `${row.original.raw_value.slice(0, 40)}...`
            : row.original.raw_value}
        </span>
      ),
    },
  ];
}

function ImportDetailSection({
  importId,
  closeHref,
}: {
  importId: string;
  closeHref: string;
}) {
  const queries = getBrowserQueries();
  const detailQuery = useQuery({
    ...queries.importDetail(importId),
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      return status && inProgressStatuses.has(status) ? 3000 : false;
    },
  });
  const errorsQuery = useQuery(queries.importErrors(importId));
  const errorColumns = buildErrorColumns();

  if (detailQuery.isPending) {
    return (
      <Paper sx={{ p: 2.5 }}>
        <Skeleton variant="text" width="30%" height={28} />
        <Skeleton variant="rounded" height={110} sx={{ mt: 1.5 }} />
      </Paper>
    );
  }
  if (detailQuery.isError) {
    return (
      <QueryErrorNotice
        message="Detail import tidak dapat dimuat."
        onRetry={() => {
          void detailQuery.refetch();
        }}
      />
    );
  }
  const item = detailQuery.data;

  return (
    <Stack spacing={2}>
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
            Detail import
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {item.id}
          </Typography>
        </Box>
        <Link href={closeHref} className="link-accent" style={{ fontSize: "0.78rem" }}>
          Tutup detail
        </Link>
      </Box>

      <Paper sx={{ p: 2.25 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: {
              xs: "repeat(2, minmax(0, 1fr))",
              md: "repeat(4, minmax(0, 1fr))",
            },
            gap: 2,
          }}
        >
          <Fact
            label="Status"
            value={
              <StatusDot
                tone={importStatusTone(item.status)}
                label={importStatusLabel(item.status)}
              />
            }
          />
          <Fact label="File" value={item.filename} />
          <Fact label="Source" value={importSourceLabel(item.source_type)} />
          <Fact
            label="Baris"
            value={`${formatCount(item.valid_rows)} valid · ${formatCount(item.invalid_rows)} error · ${formatCount(item.total_rows)} total`}
          />
          <Fact
            label="Checksum"
            value={<span style={{ fontFamily: fontFamilies.mono, fontSize: "0.7rem" }}>{item.checksum}</span>}
          />
          <Fact
            label="Raw source"
            value={<span style={{ fontFamily: fontFamilies.mono, fontSize: "0.7rem" }}>{item.raw_source_id}</span>}
          />
          <Fact label="Diterima" value={formatDateTime(item.received_at)} />
          <Fact label="Selesai" value={formatDateTime(item.completed_at)} />
        </Box>
        {inProgressStatuses.has(item.status) ? (
          <Alert severity="info" variant="outlined" sx={{ mt: 2 }}>
            Import sedang diproses worker. Status akan diperbarui otomatis.
          </Alert>
        ) : null}
      </Paper>

      <Box>
        <Typography variant="h4" component="h3" sx={{ mb: 1 }}>
          Error baris
        </Typography>
        {errorsQuery.isPending ? (
          <TableSkeleton rows={3} columns={5} />
        ) : errorsQuery.isError ? (
          <QueryErrorNotice
            message="Error baris tidak dapat dimuat."
            onRetry={() => {
              void errorsQuery.refetch();
            }}
          />
        ) : (
          <DataTable
            columns={errorColumns}
            data={errorsQuery.data.data}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Error baris import"
            minWidth={720}
            emptyState={
              <Typography variant="body2" color="text.secondary">
                Tidak ada error baris pada import ini.
              </Typography>
            }
          />
        )}
      </Box>
    </Stack>
  );
}

export function ImportsView({ canUpload }: { canUpload: boolean }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const query = parseIngestionSearchParams(Object.fromEntries(searchParams.entries()));
  const queries = getBrowserQueries();
  const providerAccountsQuery = useQuery(queries.providerAccounts());
  const bankAccountsQuery = useQuery(queries.bankAccounts());
  const providerAccounts: ProviderAccount[] = providerAccountsQuery.data?.data ?? [];
  const bankAccounts: BankAccount[] = bankAccountsQuery.data?.data ?? [];
  const apiFilters = ingestionApiFilters(query);
  const importsQuery = useQuery({
    ...queries.importsList(apiFilters),
    refetchInterval: (tanstackQuery) => {
      const items = tanstackQuery.state.data?.data ?? [];
      return items.some((item) => inProgressStatuses.has(item.status)) ? 3000 : false;
    },
  });

  const goTo = (next: IngestionQueueQuery) => {
    const queryString = buildIngestionQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const selectHref = (importId: string) =>
    ingestionHref({ ...query, import_id: importId });

  const columns = buildImportColumns(query, query.import_id, selectHref);
  const imports = importsQuery.data?.data ?? [];

  return (
    <Stack spacing={2.5}>
      <Box component="header">
        <Typography variant="h2" component="h2">
          Ingestion
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
          Status import, error per baris, dan upload file provider report atau bank statement.
        </Typography>
      </Box>

      {!canUpload ? (
        <Alert severity="info" variant="outlined">
          Admin memiliki akses baca saja untuk ingestion. Upload file dilakukan analyst atau
          supervisor.
        </Alert>
      ) : null}

      {canUpload ? (
        <ImportUploadForm
          providerAccounts={providerAccounts}
          bankAccounts={bankAccounts}
          onUploaded={(importId) => {
            void queryClient.invalidateQueries({ queryKey: queryKeys.imports.all() });
            goTo({ ...query, import_id: importId });
          }}
        />
      ) : null}

      <Paper component="section" aria-label="Filter import" sx={{ p: 2 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 220px)) auto" },
            gap: 1.5,
            alignItems: "center",
          }}
        >
          <TextField
            select
            label="Status"
            value={query.status ?? ""}
            onChange={(event) => {
              const value = event.target.value;
              const status = ingestionStatusValues.find((item) => item === value);
              goTo({ ...query, status, import_id: undefined });
            }}
            fullWidth
          >
            <MenuItem value="">Semua status</MenuItem>
            {ingestionStatusValues.map((value) => (
              <MenuItem key={value} value={value}>
                {importStatusLabel(value)}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            label="Source type"
            value={query.source_type ?? ""}
            onChange={(event) => {
              const value = event.target.value;
              const sourceType = ingestionSourceValues.find((item) => item === value);
              goTo({ ...query, source_type: sourceType, import_id: undefined });
            }}
            fullWidth
          >
            <MenuItem value="">Semua source</MenuItem>
            {ingestionSourceValues.map((value) => (
              <MenuItem key={value} value={value}>
                {importSourceLabel(value)}
              </MenuItem>
            ))}
          </TextField>
          <Box>
            <Button
              variant="text"
              size="small"
              onClick={() => goTo({})}
              disabled={!query.status && !query.source_type && !query.import_id}
            >
              Reset
            </Button>
          </Box>
        </Box>
      </Paper>

      {importsQuery.isFetching && !importsQuery.isPending ? (
        <LinearProgress aria-label="Memuat import" />
      ) : null}

      {importsQuery.isPending ? (
        <TableSkeleton rows={6} columns={6} />
      ) : importsQuery.isError ? (
        <QueryErrorNotice
          message="Daftar import tidak dapat dimuat."
          onRetry={() => {
            void importsQuery.refetch();
          }}
        />
      ) : (
        <DataTable
          columns={columns}
          data={imports}
          getRowId={(row) => row.id}
          dense
          ariaLabel="Daftar import"
          minWidth={900}
          emptyState={
            <Typography variant="body2" color="text.secondary">
              {query.status || query.source_type
                ? "Tidak ada import yang cocok dengan filter."
                : "Belum ada file yang diimpor."}
            </Typography>
          }
        />
      )}

      {query.import_id ? (
        <ImportDetailSection
          importId={query.import_id}
          closeHref={ingestionHref({ ...query, import_id: undefined })}
        />
      ) : null}
    </Stack>
  );
}
