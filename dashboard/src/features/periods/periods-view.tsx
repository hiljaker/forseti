"use client";

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogTitle from "@mui/material/DialogTitle";
import LinearProgress from "@mui/material/LinearProgress";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";

import { getBrowserApi } from "@/api/browser";
import type { Period } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import {
  periodStatusLabel,
  periodStatusTone,
} from "@/lib/domain/status";
import { formatDateRange, formatDateTime } from "@/lib/format/date";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";

import {
  buildPeriodsQueryString,
  parsePeriodsSearchParams,
  periodStatusValues,
  periodsApiFilters,
  type PeriodsQueueQuery,
} from "./filters";
import { PeriodCreateForm } from "./period-create-form";

export function PeriodsView({
  canCreate,
  canClose,
  canRequestReopen,
}: {
  canCreate: boolean;
  canClose: boolean;
  canRequestReopen: boolean;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const query = parsePeriodsSearchParams(Object.fromEntries(searchParams.entries()));
  const queries = getBrowserQueries();
  const periodsQuery = useQuery(queries.periodsList(periodsApiFilters(query)));

  const [closeTarget, setCloseTarget] = useState<Period | null>(null);
  const [closeNote, setCloseNote] = useState("");
  const [closeError, setCloseError] = useState<string | null>(null);
  const [isClosing, setIsClosing] = useState(false);

  const [reopenTarget, setReopenTarget] = useState<Period | null>(null);
  const [reopenReason, setReopenReason] = useState("");
  const [reopenError, setReopenError] = useState<string | null>(null);
  const [isRequestingReopen, setIsRequestingReopen] = useState(false);

  const goTo = (next: PeriodsQueueQuery) => {
    const queryString = buildPeriodsQueryString(next);
    router.replace(queryString ? `${pathname}?${queryString}` : pathname, { scroll: false });
  };

  const refreshPeriods = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.periods.all() }),
      queryClient.invalidateQueries({ queryKey: queryKeys.reports.all() }),
    ]);
  };

  const openCloseDialog = (period: Period) => {
    setCloseTarget(period);
    setCloseNote("");
    setCloseError(null);
  };

  const openReopenDialog = (period: Period) => {
    setReopenTarget(period);
    setReopenReason("");
    setReopenError(null);
  };

  const confirmClose = async () => {
    if (!closeTarget) {
      return;
    }
    setCloseError(null);
    setIsClosing(true);
    try {
      await getBrowserApi().periods.close(closeTarget.id, closeNote.trim() || undefined);
      notify("Periode ditutup.", "success");
      setCloseTarget(null);
      await refreshPeriods();
    } catch (error) {
      setCloseError(normalizeApiError(error).message);
    } finally {
      setIsClosing(false);
    }
  };

  const confirmRequestReopen = async () => {
    if (!reopenTarget) {
      return;
    }
    const reason = reopenReason.trim();
    if (!reason) {
      setReopenError("Alasan reopen wajib diisi.");
      return;
    }
    setReopenError(null);
    setIsRequestingReopen(true);
    try {
      await getBrowserApi().periods.requestReopen(reopenTarget.id, { reason });
      notify("Permintaan reopen dikirim dan menunggu approval supervisor.", "info");
      setReopenTarget(null);
      await refreshPeriods();
      await queryClient.invalidateQueries({ queryKey: queryKeys.approvals.all() });
    } catch (error) {
      setReopenError(normalizeApiError(error).message);
    } finally {
      setIsRequestingReopen(false);
    }
  };

  const columns: ColumnDef<Period, unknown>[] = [
    {
      id: "period",
      header: "Periode",
      meta: { width: 260 },
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.82rem", fontWeight: 600 }}>
            {formatDateRange(row.original.start_date, row.original.end_date)}
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {row.original.timezone} · v{row.original.version}
          </Typography>
        </Box>
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => (
        <StatusDot
          tone={periodStatusTone(row.original.status)}
          label={periodStatusLabel(row.original.status)}
        />
      ),
    },
    {
      id: "lifecycle",
      header: "Riwayat status",
      cell: ({ row }) => (
        <Box>
          {row.original.closed_at ? (
            <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>
              Ditutup {formatDateTime(row.original.closed_at)}
            </Typography>
          ) : null}
          {row.original.reopened_at ? (
            <Typography variant="caption" color="text.secondary" sx={{ display: "block" }}>
              Dibuka kembali {formatDateTime(row.original.reopened_at)}
            </Typography>
          ) : null}
          {!row.original.closed_at && !row.original.reopened_at ? (
            <Typography variant="caption" color="text.secondary">
              Belum ditutup
            </Typography>
          ) : null}
        </Box>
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
      cell: ({ row }) => {
        const period = row.original;
        const canClosePeriod =
          canClose && (period.status === "open" || period.status === "reopened");
        const canReopenPeriod = canRequestReopen && period.status === "closed";
        if (!canClosePeriod && !canReopenPeriod) {
          return (
            <Typography variant="caption" color="text.secondary">
              {period.status === "pending_reopen" ? "Menunggu approval" : "-"}
            </Typography>
          );
        }
        return (
          <Stack direction="row" spacing={1}>
            {canClosePeriod ? (
              <Button
                variant="outlined"
                size="small"
                onClick={() => openCloseDialog(period)}
                sx={{ minHeight: 28, px: 1.25, fontSize: "0.74rem" }}
              >
                Tutup periode
              </Button>
            ) : null}
            {canReopenPeriod ? (
              <Button
                variant="outlined"
                size="small"
                onClick={() => openReopenDialog(period)}
                sx={{ minHeight: 28, px: 1.25, fontSize: "0.74rem" }}
              >
                Minta reopen
              </Button>
            ) : null}
          </Stack>
        );
      },
    },
  ];

  const periods = periodsQuery.data?.data ?? [];

  return (
    <Stack spacing={2.5}>
      <Box component="header">
        <Typography variant="h2" component="h2">
          Periods
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
          Status periode GMT+7, close dengan gate exception, dan permintaan reopen lewat
          approval.
        </Typography>
      </Box>

      {canCreate ? (
        <PeriodCreateForm
          onCreated={() => {
            void refreshPeriods();
          }}
        />
      ) : null}

      <Paper component="section" aria-label="Filter periode" sx={{ p: 2 }}>
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", sm: "minmax(0, 220px) auto" },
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
              goTo({ status: periodStatusValues.find((item) => item === value) });
            }}
            fullWidth
          >
            <MenuItem value="">Semua status</MenuItem>
            {periodStatusValues.map((value) => (
              <MenuItem key={value} value={value}>
                {periodStatusLabel(value)}
              </MenuItem>
            ))}
          </TextField>
          <Box>
            <Button variant="text" size="small" disabled={!query.status} onClick={() => goTo({})}>
              Reset
            </Button>
          </Box>
        </Box>
      </Paper>

      {periodsQuery.isFetching && !periodsQuery.isPending ? (
        <LinearProgress aria-label="Memuat periode" />
      ) : null}

      {periodsQuery.isPending ? (
        <TableSkeleton rows={4} columns={5} />
      ) : periodsQuery.isError ? (
        <QueryErrorNotice
          message="Daftar periode tidak dapat dimuat."
          onRetry={() => {
            void periodsQuery.refetch();
          }}
        />
      ) : (
        <DataTable
          columns={columns}
          data={periods}
          getRowId={(row) => row.id}
          dense
          ariaLabel="Daftar periode"
          minWidth={860}
          emptyState={
            <Typography variant="body2" color="text.secondary">
              {query.status
                ? "Tidak ada periode dengan status tersebut."
                : "Belum ada periode. Admin dapat membuat periode baru."}
            </Typography>
          }
        />
      )}

      <Dialog
        open={closeTarget !== null}
        onClose={() => {
          if (!isClosing) setCloseTarget(null);
        }}
        maxWidth="sm"
        fullWidth
        aria-labelledby="close-period-title"
      >
        <DialogTitle id="close-period-title">Tutup periode</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary">
            {closeTarget
              ? `Tutup periode ${formatDateRange(closeTarget.start_date, closeTarget.end_date)}? Close ditolak jika masih ada exception critical/high terbuka.`
              : ""}
          </Typography>
          <Stack spacing={1.5} sx={{ mt: 2 }}>
            {closeError ? (
              <Alert severity="error" variant="outlined" role="alert">
                {closeError}
              </Alert>
            ) : null}
            <TextField
              label="Catatan (wajib jika ada exception medium/low terbuka)"
              value={closeNote}
              onChange={(event) => setCloseNote(event.target.value)}
              multiline
              minRows={2}
              fullWidth
              disabled={isClosing}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button variant="text" onClick={() => setCloseTarget(null)} disabled={isClosing}>
            Batal
          </Button>
          <Button
            variant="contained"
            loading={isClosing}
            disabled={isClosing}
            onClick={() => {
              void confirmClose();
            }}
          >
            Tutup periode
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog
        open={reopenTarget !== null}
        onClose={() => {
          if (!isRequestingReopen) setReopenTarget(null);
        }}
        maxWidth="sm"
        fullWidth
        aria-labelledby="reopen-period-title"
      >
        <DialogTitle id="reopen-period-title">Minta reopen periode</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary">
            {reopenTarget
              ? `Permintaan reopen untuk periode ${formatDateRange(reopenTarget.start_date, reopenTarget.end_date)} membutuhkan approval. Status baru berubah setelah disetujui.`
              : ""}
          </Typography>
          <Stack spacing={1.5} sx={{ mt: 2 }}>
            {reopenError ? (
              <Alert severity="error" variant="outlined" role="alert">
                {reopenError}
              </Alert>
            ) : null}
            <TextField
              label="Alasan reopen"
              value={reopenReason}
              onChange={(event) => setReopenReason(event.target.value)}
              multiline
              minRows={3}
              fullWidth
              disabled={isRequestingReopen}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button
            variant="text"
            onClick={() => setReopenTarget(null)}
            disabled={isRequestingReopen}
          >
            Batal
          </Button>
          <Button
            variant="contained"
            loading={isRequestingReopen}
            disabled={isRequestingReopen}
            onClick={() => {
              void confirmRequestReopen();
            }}
          >
            Kirim permintaan
          </Button>
        </DialogActions>
      </Dialog>
    </Stack>
  );
}
