"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import type { BankAccount, Period, ProviderAccount, Schemas } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import { formatDateRange } from "@/lib/format/date";
import { useSnackbar } from "@/providers/snackbar-provider";

import { runCreateSchema, type RunCreateValues } from "./run-create-schema";

const runFields = ["provider_account_id", "layer", "bank_account_id", "period_id", "from", "to"] as const;

export function RunCreateForm({
  providerAccounts,
  bankAccounts,
  periods,
  onCreated,
}: {
  providerAccounts: ProviderAccount[];
  bankAccounts: BankAccount[];
  periods: Period[];
  onCreated: (runId: string) => void;
}) {
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    setError,
    formState: { isSubmitting },
  } = useForm<RunCreateValues>({
    resolver: zodResolver(runCreateSchema),
    defaultValues: {
      provider_account_id: "",
      layer: "payment",
      bank_account_id: "",
      period_id: "",
      from: "",
      to: "",
    },
  });

  const layer = useWatch({ control, name: "layer" });
  const openPeriods = periods.filter(
    (period) => period.status === "open" || period.status === "reopened",
  );

  const submit = async (values: RunCreateValues) => {
    setFormError(null);
    try {
      const payload: Schemas["ReconciliationRunCreate"] = {
        provider_account_id: values.provider_account_id,
        layer: values.layer,
        from: values.from,
        to: values.to,
        ...(values.layer === "bank" && values.bank_account_id
          ? { bank_account_id: values.bank_account_id }
          : {}),
        ...(values.period_id ? { period_id: values.period_id } : {}),
      };
      const result = await getBrowserApi().runs.create(payload);
      notify(`Run #${result.run_number} dibuat dan masuk queue.`, "success");
      onCreated(result.run_id);
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = runFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) {
        setFormError(apiError.message);
      }
    }
  };

  return (
    <Paper component="section" aria-label="Buat reconciliation run" sx={{ p: 2.5 }}>
      <Typography variant="h3" component="h2">
        Trigger run
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, mb: 2 }}>
        Run diproses async oleh worker. Rentang tanggal harus berada dalam periode bila
        periode dipilih.
      </Typography>
      <Box
        component="form"
        noValidate
        onSubmit={handleSubmit((values) => {
          void submit(values);
        })}
      >
        <Stack spacing={2}>
          {formError ? (
            <Alert severity="error" variant="outlined" role="alert">
              {formError}
            </Alert>
          ) : null}
          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))", lg: "repeat(3, minmax(0, 1fr))" },
              gap: 2,
            }}
          >
            <FormTextField
              control={control}
              name="provider_account_id"
              label="Provider account"
              select
              fullWidth
              disabled={isSubmitting}
            >
              <MenuItem value="" disabled>
                Pilih provider account
              </MenuItem>
              {providerAccounts.map((account) => (
                <MenuItem key={account.id} value={account.id}>
                  {account.name} · {account.provider_code}
                </MenuItem>
              ))}
            </FormTextField>
            <FormTextField
              control={control}
              name="layer"
              label="Layer"
              select
              fullWidth
              disabled={isSubmitting}
            >
              <MenuItem value="payment">Payment</MenuItem>
              <MenuItem value="bank">Bank</MenuItem>
            </FormTextField>
            {layer === "bank" ? (
              <FormTextField
                control={control}
                name="bank_account_id"
                label="Bank account"
                select
                fullWidth
                disabled={isSubmitting}
              >
                <MenuItem value="" disabled>
                  Pilih bank account
                </MenuItem>
                {bankAccounts.map((account) => (
                  <MenuItem key={account.id} value={account.id}>
                    {account.bank_name} · {account.account_number_masked}
                  </MenuItem>
                ))}
              </FormTextField>
            ) : (
              <Box sx={{ display: { xs: "none", lg: "block" } }} />
            )}
            <FormTextField
              control={control}
              name="period_id"
              label="Periode (opsional)"
              select
              fullWidth
              disabled={isSubmitting}
            >
              <MenuItem value="">Tanpa periode</MenuItem>
              {openPeriods.map((period) => (
                <MenuItem key={period.id} value={period.id}>
                  {formatDateRange(period.start_date, period.end_date)}
                </MenuItem>
              ))}
            </FormTextField>
            <FormTextField
              control={control}
              name="from"
              label="Dari tanggal"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <FormTextField
              control={control}
              name="to"
              label="Sampai tanggal"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" loading={isSubmitting} disabled={isSubmitting}>
              Jalankan run
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}
