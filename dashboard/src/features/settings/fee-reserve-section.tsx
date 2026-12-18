"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import type { FeeSchedule, ReservePolicy } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { FormTextField } from "@/components/forms/form-text-field";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";

import {
  feeScheduleCreateSchema,
  reservePolicyCreateSchema,
  type FeeScheduleCreateValues,
  type ReservePolicyCreateValues,
} from "./schemas";

const feeFields = [
  "percentage",
  "fixed_fee_minor",
  "vat_rate",
  "withholding_rate",
  "withholding_basis",
  "fee_timing",
  "fee_tolerance_minor",
  "effective_from",
] as const;

const reserveFields = [
  "basis",
  "rate",
  "release_delay_days",
  "release_frequency",
  "minimum_balance_minor",
  "allowed_negative_minor",
  "early_release_on_refund",
  "effective_from",
] as const;

function FeeCreateForm({ providerAccountID, today }: { providerAccountID: string; today: string }) {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<FeeScheduleCreateValues>({
    resolver: zodResolver(feeScheduleCreateSchema),
    defaultValues: {
      percentage: "0.025",
      fixed_fee_minor: "0",
      vat_rate: "0.11",
      withholding_rate: "0",
      withholding_basis: "gross",
      fee_timing: "at_settlement",
      fee_tolerance_minor: "0",
      effective_from: today,
    },
  });

  const submit = async (values: FeeScheduleCreateValues) => {
    setFormError(null);
    try {
      await getBrowserApi().configuration.createFeeSchedule(providerAccountID, {
        percentage: Number(values.percentage),
        fixed_fee_minor: Number(values.fixed_fee_minor),
        vat_rate: Number(values.vat_rate),
        withholding_rate: Number(values.withholding_rate),
        withholding_basis: values.withholding_basis,
        fee_timing: values.fee_timing,
        fee_tolerance_minor: Number(values.fee_tolerance_minor),
        effective_from: values.effective_from,
      });
      notify("Versi fee schedule baru dibuat.", "success");
      reset({
        percentage: "0.025",
        fixed_fee_minor: "0",
        vat_rate: "0.11",
        withholding_rate: "0",
        withholding_basis: "gross",
        fee_timing: "at_settlement",
        fee_tolerance_minor: "0",
        effective_from: today,
      });
      await queryClient.invalidateQueries({
        queryKey: queryKeys.configuration.feeSchedules(providerAccountID),
      });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = feeFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Buat fee schedule" sx={{ p: 2.5 }}>
      <Typography variant="h4" component="h3" sx={{ mb: 1.5 }}>
        Tambah versi fee schedule
      </Typography>
      <Box
        component="form"
        noValidate
        onSubmit={handleSubmit((values) => {
          void submit(values);
        })}
      >
        <Stack spacing={1.5}>
          {formError ? (
            <Alert severity="error" variant="outlined" role="alert">
              {formError}
            </Alert>
          ) : null}
          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))", lg: "repeat(4, minmax(0, 1fr))" },
              gap: 1.5,
            }}
          >
            <FormTextField control={control} name="percentage" label="Percentage (0.025 = 2.5%)" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="fixed_fee_minor" label="Fixed fee minor" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="vat_rate" label="VAT rate" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="withholding_rate" label="Withholding rate" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="withholding_basis" label="Withholding basis" select fullWidth disabled={isSubmitting}>
              <MenuItem value="gross">gross</MenuItem>
              <MenuItem value="fee">fee</MenuItem>
            </FormTextField>
            <FormTextField control={control} name="fee_timing" label="Fee timing" select fullWidth disabled={isSubmitting}>
              <MenuItem value="at_settlement">at_settlement</MenuItem>
              <MenuItem value="at_payout">at_payout</MenuItem>
            </FormTextField>
            <FormTextField control={control} name="fee_tolerance_minor" label="Fee tolerance minor" fullWidth disabled={isSubmitting} />
            <FormTextField
              control={control}
              name="effective_from"
              label="Effective from"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
              Simpan fee schedule
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

function ReserveCreateForm({ providerAccountID, today }: { providerAccountID: string; today: string }) {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<ReservePolicyCreateValues>({
    resolver: zodResolver(reservePolicyCreateSchema),
    defaultValues: {
      basis: "gross",
      rate: "0.05",
      release_delay_days: "90",
      release_frequency: "monthly",
      minimum_balance_minor: "0",
      allowed_negative_minor: "0",
      early_release_on_refund: "false",
      effective_from: today,
    },
  });

  const submit = async (values: ReservePolicyCreateValues) => {
    setFormError(null);
    try {
      await getBrowserApi().configuration.createReservePolicy(providerAccountID, {
        basis: values.basis,
        rate: Number(values.rate),
        release_delay_days: Number(values.release_delay_days),
        release_frequency: values.release_frequency,
        minimum_balance_minor: Number(values.minimum_balance_minor),
        allowed_negative_minor: Number(values.allowed_negative_minor),
        early_release_on_refund: values.early_release_on_refund === "true",
        effective_from: values.effective_from,
      });
      notify("Versi reserve policy baru dibuat.", "success");
      reset({
        basis: "gross",
        rate: "0.05",
        release_delay_days: "90",
        release_frequency: "monthly",
        minimum_balance_minor: "0",
        allowed_negative_minor: "0",
        early_release_on_refund: "false",
        effective_from: today,
      });
      await queryClient.invalidateQueries({
        queryKey: queryKeys.configuration.reservePolicies(providerAccountID),
      });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = reserveFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Buat reserve policy" sx={{ p: 2.5 }}>
      <Typography variant="h4" component="h3" sx={{ mb: 1.5 }}>
        Tambah versi reserve policy
      </Typography>
      <Box
        component="form"
        noValidate
        onSubmit={handleSubmit((values) => {
          void submit(values);
        })}
      >
        <Stack spacing={1.5}>
          {formError ? (
            <Alert severity="error" variant="outlined" role="alert">
              {formError}
            </Alert>
          ) : null}
          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))", lg: "repeat(4, minmax(0, 1fr))" },
              gap: 1.5,
            }}
          >
            <FormTextField control={control} name="basis" label="Basis" select fullWidth disabled={isSubmitting}>
              <MenuItem value="gross">gross</MenuItem>
              <MenuItem value="net">net</MenuItem>
            </FormTextField>
            <FormTextField control={control} name="rate" label="Rate (0.05 = 5%)" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="release_delay_days" label="Release delay (hari)" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="release_frequency" label="Release frequency" select fullWidth disabled={isSubmitting}>
              <MenuItem value="daily">daily</MenuItem>
              <MenuItem value="weekly">weekly</MenuItem>
              <MenuItem value="monthly">monthly</MenuItem>
            </FormTextField>
            <FormTextField control={control} name="minimum_balance_minor" label="Minimum balance minor" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="allowed_negative_minor" label="Allowed negative minor" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="early_release_on_refund" label="Early release on refund" select fullWidth disabled={isSubmitting}>
              <MenuItem value="false">Tidak</MenuItem>
              <MenuItem value="true">Ya</MenuItem>
            </FormTextField>
            <FormTextField
              control={control}
              name="effective_from"
              label="Effective from"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
              Simpan reserve policy
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

export function SettingsFeeReserveSection({
  canWrite,
  today,
}: {
  canWrite: boolean;
  today: string;
}) {
  const queries = getBrowserQueries();
  const providerQuery = useQuery(queries.providerAccounts());
  const [selectedProviderId, setSelectedProviderId] = useState("");
  const providers = providerQuery.data?.data ?? [];
  const effectiveProviderId = selectedProviderId || providers[0]?.id || "";
  const feeQuery = useQuery({
    ...queries.feeSchedules(effectiveProviderId),
    enabled: Boolean(effectiveProviderId),
  });
  const reserveQuery = useQuery({
    ...queries.reservePolicies(effectiveProviderId),
    enabled: Boolean(effectiveProviderId),
  });

  const feeColumns: ColumnDef<FeeSchedule, unknown>[] = [
    {
      id: "version",
      header: "Versi",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `v${row.original.version}`,
    },
    {
      id: "rate",
      header: "Percentage",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `${(Number(row.original.percentage) * 100).toFixed(2)}%`,
    },
    {
      id: "fixed",
      header: "Fixed",
      meta: { align: "right", mono: true },
      cell: ({ row }) => row.original.fixed_fee_minor,
    },
    {
      id: "vat",
      header: "VAT",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `${(Number(row.original.vat_rate) * 100).toFixed(0)}%`,
    },
    {
      id: "timing",
      header: "Timing",
      cell: ({ row }) => row.original.fee_timing,
    },
    {
      id: "tolerance",
      header: "Tolerance",
      meta: { align: "right", mono: true },
      cell: ({ row }) => row.original.fee_tolerance_minor,
    },
    {
      id: "effective",
      header: "Effective",
      cell: ({ row }) =>
        `${row.original.effective_from}${row.original.effective_to ? ` - ${row.original.effective_to}` : ""}`,
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => row.original.status,
    },
  ];

  const reserveColumns: ColumnDef<ReservePolicy, unknown>[] = [
    {
      id: "version",
      header: "Versi",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `v${row.original.version}`,
    },
    {
      id: "basis",
      header: "Basis",
      cell: ({ row }) => row.original.basis,
    },
    {
      id: "rate",
      header: "Rate",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `${(Number(row.original.rate) * 100).toFixed(2)}%`,
    },
    {
      id: "delay",
      header: "Delay",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `${row.original.release_delay_days} hari`,
    },
    {
      id: "frequency",
      header: "Frequency",
      cell: ({ row }) => row.original.release_frequency,
    },
    {
      id: "minimum",
      header: "Min balance",
      meta: { align: "right", mono: true },
      cell: ({ row }) => row.original.minimum_balance_minor,
    },
    {
      id: "negative",
      header: "Allowed negative",
      meta: { align: "right", mono: true },
      cell: ({ row }) => row.original.allowed_negative_minor,
    },
    {
      id: "effective",
      header: "Effective",
      cell: ({ row }) => row.original.effective_from,
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => row.original.status,
    },
  ];

  return (
    <Stack spacing={2.5}>
      {!canWrite ? (
        <Alert severity="info" variant="outlined">
          Fee schedule dan reserve policy hanya dapat diubah admin. Anda dapat melihat versi
          yang berlaku.
        </Alert>
      ) : null}

      <Paper component="section" aria-label="Pilih provider account" sx={{ p: 2 }}>
        {providers.length === 0 ? (
          <Typography variant="body2" color="text.secondary">
            Belum ada provider account.{" "}
            <Link href="/settings?tab=accounts" className="link-accent">
              Tambah di tab Provider &amp; bank
            </Link>
            .
          </Typography>
        ) : (
          <TextField
            select
            label="Provider account"
            value={effectiveProviderId}
            onChange={(event) => setSelectedProviderId(event.target.value)}
            sx={{ minWidth: { xs: "100%", sm: 320 } }}
          >
            {providers.map((provider) => (
              <MenuItem key={provider.id} value={provider.id}>
                {provider.name} · {provider.provider_code}
              </MenuItem>
            ))}
          </TextField>
        )}
      </Paper>

      {effectiveProviderId ? (
        <>
          <Box component="section">
            <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
              Fee schedules
            </Typography>
            {feeQuery.isPending ? (
              <TableSkeleton rows={3} columns={7} />
            ) : feeQuery.isError ? (
              <QueryErrorNotice message="Fee schedule tidak dapat dimuat." onRetry={() => { void feeQuery.refetch(); }} />
            ) : (
              <DataTable
                columns={feeColumns}
                data={feeQuery.data.data}
                getRowId={(row) => row.id}
                dense
                ariaLabel="Fee schedules"
                minWidth={900}
                emptyState={
                  <Typography variant="body2" color="text.secondary">
                    Belum ada fee schedule untuk provider ini.
                  </Typography>
                }
              />
            )}
            {canWrite ? (
              <Box sx={{ mt: 2 }}>
                <FeeCreateForm providerAccountID={effectiveProviderId} today={today} />
              </Box>
            ) : null}
          </Box>

          <Box component="section">
            <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
              Reserve policies
            </Typography>
            {reserveQuery.isPending ? (
              <TableSkeleton rows={3} columns={8} />
            ) : reserveQuery.isError ? (
              <QueryErrorNotice message="Reserve policy tidak dapat dimuat." onRetry={() => { void reserveQuery.refetch(); }} />
            ) : (
              <DataTable
                columns={reserveColumns}
                data={reserveQuery.data.data}
                getRowId={(row) => row.id}
                dense
                ariaLabel="Reserve policies"
                minWidth={980}
                emptyState={
                  <Typography variant="body2" color="text.secondary">
                    Belum ada reserve policy untuk provider ini.
                  </Typography>
                }
              />
            )}
            {canWrite ? (
              <Box sx={{ mt: 2 }}>
                <ReserveCreateForm providerAccountID={effectiveProviderId} today={today} />
              </Box>
            ) : null}
          </Box>
        </>
      ) : null}
    </Stack>
  );
}
