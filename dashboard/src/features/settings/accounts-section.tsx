"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import type { BankAccount, ProviderAccount } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { FormTextField } from "@/components/forms/form-text-field";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";

import {
  bankAccountCreateSchema,
  providerAccountCreateSchema,
  type BankAccountCreateValues,
  type ProviderAccountCreateValues,
} from "./schemas";

const providerFields = ["provider_code", "name", "external_account_ref"] as const;
const bankFields = ["bank_name", "account_number_masked", "currency"] as const;

function ProviderCreateForm() {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<ProviderAccountCreateValues>({
    resolver: zodResolver(providerAccountCreateSchema),
    defaultValues: { provider_code: "alpha", name: "", external_account_ref: "" },
  });

  const submit = async (values: ProviderAccountCreateValues) => {
    setFormError(null);
    try {
      await getBrowserApi().accounts.createProviderAccount(values);
      notify("Provider account dibuat.", "success");
      reset();
      await queryClient.invalidateQueries({ queryKey: queryKeys.accounts.providerAccounts() });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = providerFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Tambah provider account" sx={{ p: 2.5 }}>
      <Typography variant="h4" component="h3" sx={{ mb: 1.5 }}>
        Tambah provider account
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
              gridTemplateColumns: { xs: "1fr", sm: "repeat(3, minmax(0, 1fr))" },
              gap: 1.5,
            }}
          >
            <FormTextField
              control={control}
              name="provider_code"
              label="Provider code"
              select
              fullWidth
              disabled={isSubmitting}
            >
              <MenuItem value="alpha">alpha</MenuItem>
              <MenuItem value="beta">beta</MenuItem>
            </FormTextField>
            <FormTextField
              control={control}
              name="name"
              label="Nama"
              fullWidth
              disabled={isSubmitting}
            />
            <FormTextField
              control={control}
              name="external_account_ref"
              label="External account ref"
              fullWidth
              disabled={isSubmitting}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
              Simpan provider
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

function BankCreateForm() {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<BankAccountCreateValues>({
    resolver: zodResolver(bankAccountCreateSchema),
    defaultValues: { bank_name: "", account_number_masked: "", currency: "IDR" },
  });

  const submit = async (values: BankAccountCreateValues) => {
    setFormError(null);
    try {
      await getBrowserApi().accounts.createBankAccount({
        ...values,
        currency: values.currency.toUpperCase(),
      });
      notify("Bank account dibuat.", "success");
      reset();
      await queryClient.invalidateQueries({ queryKey: queryKeys.accounts.bankAccounts() });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = bankFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Tambah bank account" sx={{ p: 2.5 }}>
      <Typography variant="h4" component="h3" sx={{ mb: 1.5 }}>
        Tambah bank account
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
              gridTemplateColumns: { xs: "1fr", sm: "repeat(3, minmax(0, 1fr))" },
              gap: 1.5,
            }}
          >
            <FormTextField
              control={control}
              name="bank_name"
              label="Nama bank"
              fullWidth
              disabled={isSubmitting}
            />
            <FormTextField
              control={control}
              name="account_number_masked"
              label="Nomor rekening (masked)"
              fullWidth
              disabled={isSubmitting}
            />
            <FormTextField
              control={control}
              name="currency"
              label="Currency"
              fullWidth
              disabled={isSubmitting}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
              Simpan rekening
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

export function SettingsAccountsSection({
  canWriteProvider,
  canWriteBank,
}: {
  canWriteProvider: boolean;
  canWriteBank: boolean;
}) {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const queries = getBrowserQueries();
  const providerQuery = useQuery(queries.providerAccounts());
  const bankQuery = useQuery(queries.bankAccounts());
  const [pendingId, setPendingId] = useState<string | null>(null);

  const toggleProvider = async (account: ProviderAccount) => {
    setPendingId(account.id);
    try {
      await getBrowserApi().accounts.updateProviderAccount(account.id, {
        status: account.status === "active" ? "inactive" : "active",
      });
      notify("Status provider account diperbarui.", "success");
      await queryClient.invalidateQueries({ queryKey: queryKeys.accounts.providerAccounts() });
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingId(null);
    }
  };

  const toggleBank = async (account: BankAccount) => {
    setPendingId(account.id);
    try {
      await getBrowserApi().accounts.updateBankAccount(account.id, {
        status: account.status === "active" ? "inactive" : "active",
      });
      notify("Status bank account diperbarui.", "success");
      await queryClient.invalidateQueries({ queryKey: queryKeys.accounts.bankAccounts() });
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingId(null);
    }
  };

  const providerColumns: ColumnDef<ProviderAccount, unknown>[] = [
    {
      id: "name",
      header: "Provider account",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600 }}>{row.original.name}</Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {row.original.provider_code} · {row.original.external_account_ref}
          </Typography>
        </Box>
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => (
        <StatusDot
          tone={row.original.status === "active" ? "success" : "neutral"}
          label={row.original.status}
        />
      ),
    },
    {
      id: "actions",
      header: "Aksi",
      cell: ({ row }) =>
        canWriteProvider ? (
          <Button
            variant="outlined"
            size="small"
            loading={pendingId === row.original.id}
            disabled={pendingId !== null}
            onClick={() => {
              void toggleProvider(row.original);
            }}
            sx={{ px: 1.25, fontSize: "0.875rem" }}
          >
            {row.original.status === "active" ? "Nonaktifkan" : "Aktifkan"}
          </Button>
        ) : (
          "-"
        ),
    },
  ];

  const bankColumns: ColumnDef<BankAccount, unknown>[] = [
    {
      id: "bank",
      header: "Bank account",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600 }}>{row.original.bank_name}</Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {row.original.account_number_masked} · {row.original.currency}
          </Typography>
        </Box>
      ),
    },
    {
      id: "status",
      header: "Status",
      cell: ({ row }) => (
        <StatusDot
          tone={row.original.status === "active" ? "success" : "neutral"}
          label={row.original.status}
        />
      ),
    },
    {
      id: "actions",
      header: "Aksi",
      cell: ({ row }) =>
        canWriteBank ? (
          <Button
            variant="outlined"
            size="small"
            loading={pendingId === row.original.id}
            disabled={pendingId !== null}
            onClick={() => {
              void toggleBank(row.original);
            }}
            sx={{ px: 1.25, fontSize: "0.875rem" }}
          >
            {row.original.status === "active" ? "Nonaktifkan" : "Aktifkan"}
          </Button>
        ) : (
          "-"
        ),
    },
  ];

  return (
    <Stack spacing={2.5}>
      {!canWriteProvider || !canWriteBank ? (
        <Alert severity="info" variant="outlined">
          Anda memiliki akses baca untuk konfigurasi akun. Perubahan provider/bank account
          hanya dapat dilakukan admin.
        </Alert>
      ) : null}

      <Box component="section">
        <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
          Provider accounts
        </Typography>
        {providerQuery.isPending ? (
          <TableSkeleton rows={3} columns={3} />
        ) : providerQuery.isError ? (
          <QueryErrorNotice message="Provider accounts tidak dapat dimuat." onRetry={() => { void providerQuery.refetch(); }} />
        ) : (
          <DataTable
            columns={providerColumns}
            data={providerQuery.data.data}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Provider accounts"
            minWidth={620}
            emptyState={
              <Typography variant="body2" color="text.secondary">
                Belum ada provider account.
              </Typography>
            }
          />
        )}
        {canWriteProvider ? (
          <Box sx={{ mt: 2 }}>
            <ProviderCreateForm />
          </Box>
        ) : null}
      </Box>

      <Box component="section">
        <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
          Bank accounts
        </Typography>
        {bankQuery.isPending ? (
          <TableSkeleton rows={3} columns={3} />
        ) : bankQuery.isError ? (
          <QueryErrorNotice message="Bank accounts tidak dapat dimuat." onRetry={() => { void bankQuery.refetch(); }} />
        ) : (
          <DataTable
            columns={bankColumns}
            data={bankQuery.data.data}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Bank accounts"
            minWidth={620}
            emptyState={
              <Typography variant="body2" color="text.secondary">
                Belum ada bank account.
              </Typography>
            }
          />
        )}
        {canWriteBank ? (
          <Box sx={{ mt: 2 }}>
            <BankCreateForm />
          </Box>
        ) : null}
      </Box>
    </Stack>
  );
}
