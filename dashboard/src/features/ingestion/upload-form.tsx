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
import type { BankAccount, ProviderAccount, Schemas } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import { useSnackbar } from "@/providers/snackbar-provider";

import { importUploadSchema, type ImportUploadValues } from "./upload-schema";

const PRESIGN_THRESHOLD_BYTES = 4 * 1024 * 1024;

const uploadFieldAliases: Record<string, "source_type" | "account_id" | "file"> = {
  source_type: "source_type",
  provider_account_id: "account_id",
  bank_account_id: "account_id",
  filename: "file",
  file: "file",
  size_bytes: "file",
  object_key: "file",
};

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
    const file = values.file;
    if (!file) {
      return;
    }
    setFormError(null);
    try {
      const api = getBrowserApi();
      let result: Schemas["ImportUpload"];
      if (file.size > PRESIGN_THRESHOLD_BYTES) {
        const accountPayload =
          values.source_type === "bank_statement"
            ? { bank_account_id: values.account_id }
            : { provider_account_id: values.account_id };
        const presignRequest: Schemas["ImportPresignRequest"] = {
          source_type: values.source_type,
          ...accountPayload,
          filename: file.name,
          size_bytes: file.size,
        };
        const presign = await api.imports.presign(presignRequest);
        let uploadResponse: Response;
        try {
          uploadResponse = await fetch(presign.upload_url, {
            method: presign.method,
            headers: presign.headers,
            body: file,
          });
        } catch {
          throw new Error(
            "Upload langsung ke object storage gagal. Periksa koneksi dan konfigurasi CORS bucket.",
          );
        }
        if (!uploadResponse.ok) {
          throw new Error(
            `Upload langsung ke object storage gagal (HTTP ${uploadResponse.status}).`,
          );
        }
        result = await api.imports.complete({
          ...presignRequest,
          object_key: presign.object_key,
        });
      } else {
        const formData = new FormData();
        formData.append("file", file);
        formData.append("source_type", values.source_type);
        if (values.source_type === "bank_statement") {
          formData.append("bank_account_id", values.account_id);
        } else {
          formData.append("provider_account_id", values.account_id);
        }
        result = await api.imports.upload(formData);
      }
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
        const field = uploadFieldAliases[fieldError.field];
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
        worker. File dengan checksum sama tidak diproses ulang. File di atas 4 MB diunggah
        langsung ke object storage melalui presigned URL.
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
            render={({ field: { ref, onChange, onBlur, name, value }, fieldState: { error } }) => (
              <Box>
                <Typography
                  component="label"
                  htmlFor="import-file"
                  sx={{
                    display: "block",
                    mb: 0.75,
                    fontSize: "0.8125rem",
                    color: "text.secondary",
                  }}
                >
                  File CSV/XLSX
                </Typography>
                <Box
                  sx={{
                    position: "relative",
                    display: "flex",
                    alignItems: "center",
                    gap: 1.5,
                    minHeight: 48,
                    px: 1.5,
                    py: 1,
                    border: "1px solid",
                    borderColor: error ? "error.main" : "divider",
                    borderRadius: 1,
                    backgroundColor: "background.paper",
                    "&:focus-within": {
                      outline: "2px solid",
                      outlineColor: "primary.main",
                      outlineOffset: 2,
                    },
                  }}
                >
                  <Box
                    component="span"
                    aria-hidden="true"
                    sx={{
                      display: "inline-flex",
                      alignItems: "center",
                      justifyContent: "center",
                      minHeight: 30,
                      px: 1.5,
                      border: "1px solid",
                      borderColor: "divider",
                      borderRadius: 1,
                      fontSize: "0.78125rem",
                      fontWeight: 600,
                      flexShrink: 0,
                    }}
                  >
                    Pilih file
                  </Box>
                  <Typography
                    variant="body2"
                    color={value ? "text.primary" : "text.secondary"}
                    noWrap
                    sx={{ minWidth: 0, flex: 1 }}
                  >
                    {value ? value.name : "Belum ada file dipilih"}
                  </Typography>
                  <Box
                    component="input"
                    ref={ref}
                    id="import-file"
                    name={name}
                    type="file"
                    accept=".csv,.xlsx"
                    disabled={isSubmitting}
                    aria-label="File CSV/XLSX"
                    onChange={(event: React.ChangeEvent<HTMLInputElement>) => {
                      onChange(event.target.files?.[0] ?? null);
                    }}
                    onBlur={onBlur}
                    sx={{
                      position: "absolute",
                      inset: 0,
                      width: "100%",
                      height: "100%",
                      opacity: 0,
                      cursor: isSubmitting ? "not-allowed" : "pointer",
                      "&:disabled": { cursor: "not-allowed" },
                    }}
                  />
                </Box>
                {error?.message ? (
                  <Typography
                    variant="caption"
                    color="error"
                    sx={{ display: "block", mt: 0.75 }}
                  >
                    {error.message}
                  </Typography>
                ) : null}
              </Box>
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
