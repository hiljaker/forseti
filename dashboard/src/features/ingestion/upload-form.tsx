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
import { useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import type { BankAccount, ProviderAccount } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import { useSnackbar } from "@/providers/snackbar-provider";

import { importUploadSchema, type ImportUploadValues } from "./upload-schema";

const uploadFields = ["source_type", "account_id", "file"] as const;

export function ImportUploadForm({
  providerAccounts,
  bankAccounts,
  onUploaded,
}: {
  providerAccounts: ProviderAccount[];
  bankAccounts: BankAccount[];
  onUploaded: (importId: string) => void;
}) {
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    setValue,
    formState: { isSubmitting },
  } = useForm<ImportUploadValues>({
    resolver: zodResolver(importUploadSchema),
    defaultValues: {
      source_type: "provider_report",
      account_id: "",
      file: null,
    },
  });

  const sourceType = useWatch({ control, name: "source_type" });
  const accountOptions =
    sourceType === "bank_statement"
      ? bankAccounts.map((account) => ({
          id: account.id,
          label: `${account.bank_name} · ${account.account_number_masked}`,
        }))
      : providerAccounts.map((account) => ({
          id: account.id,
          label: `${account.name} · ${account.provider_code}`,
        }));

  const submit = async (values: ImportUploadValues) => {
    if (!values.file) {
      return;
    }
    setFormError(null);
    try {
      const formData = new FormData();
      formData.append("file", values.file);
      formData.append("source_type", values.source_type);
      if (values.source_type === "bank_statement") {
        formData.append("bank_account_id", values.account_id);
      } else {
        formData.append("provider_account_id", values.account_id);
      }
      const result = await getBrowserApi().imports.upload(formData);
      notify(
        result.duplicate
          ? "File dengan checksum yang sama sudah pernah diimpor."
          : "File diterima dan sedang diproses worker.",
        result.duplicate ? "info" : "success",
      );
      reset({ source_type: values.source_type, account_id: "", file: null });
      onUploaded(result.import_id);
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = uploadFields.find((name) => name === fieldError.field);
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
    <Paper component="section" aria-label="Upload file import" sx={{ p: 2.5 }}>
      <Typography variant="h3" component="h2">
        Upload file
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, mb: 2 }}>
        Format CSV provider report dan bank statement (.csv atau .xlsx) diproses async oleh
        worker. File dengan checksum sama tidak diproses ulang.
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
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" },
              gap: 2,
            }}
          >
            <Controller
              control={control}
              name="source_type"
              render={({ field, fieldState: { error } }) => (
                <TextField
                  select
                  label="Source type"
                  fullWidth
                  disabled={isSubmitting}
                  value={field.value}
                  name={field.name}
                  inputRef={field.ref}
                  onBlur={field.onBlur}
                  error={Boolean(error)}
                  helperText={error?.message}
                  onChange={(event) => {
                    field.onChange(event);
                    setValue("account_id", "", { shouldValidate: false });
                  }}
                >
                  <MenuItem value="provider_report">Provider report</MenuItem>
                  <MenuItem value="bank_statement">Bank statement</MenuItem>
                </TextField>
              )}
            />
            <FormTextField
              control={control}
              name="account_id"
              label={sourceType === "bank_statement" ? "Bank account" : "Provider account"}
              select
              fullWidth
              disabled={isSubmitting}
              helperText={
                accountOptions.length === 0
                  ? "Belum ada akun aktif. Buat akun di Settings terlebih dahulu."
                  : undefined
              }
            >
              <MenuItem value="" disabled>
                Pilih akun
              </MenuItem>
              {accountOptions.map((option) => (
                <MenuItem key={option.id} value={option.id}>
                  {option.label}
                </MenuItem>
              ))}
            </FormTextField>
          </Box>

          <Controller
            control={control}
            name="file"
            render={({ field: { ref, onChange, onBlur, name }, fieldState: { error } }) => (
              <TextField
                inputRef={ref}
                name={name}
                type="file"
                label="File CSV/XLSX"
                fullWidth
                disabled={isSubmitting}
                onChange={(event) => {
                  const target = event.target;
                  onChange(target instanceof HTMLInputElement ? (target.files?.[0] ?? null) : null);
                }}
                onBlur={onBlur}
                error={Boolean(error)}
                helperText={error?.message}
                slotProps={{
                  htmlInput: { accept: ".csv,.xlsx" },
                  inputLabel: { shrink: true },
                }}
              />
            )}
          />

          <Box>
            <Button type="submit" variant="contained" loading={isSubmitting} disabled={isSubmitting}>
              Upload file
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}
