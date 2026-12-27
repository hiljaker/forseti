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
import type { APIKey } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { FormTextField } from "@/components/forms/form-text-field";
import { formatDateTime } from "@/lib/format/date";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";
import { fontFamilies } from "@/theme/tokens";

import { apiKeyCreateSchema, type APIKeyCreateValues } from "./schemas";

const apiKeyFields = ["name", "role"] as const;

export function SettingsAPIKeysSection() {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const queries = getBrowserQueries();
  const keysQuery = useQuery(queries.apiKeys());
  const [createdKey, setCreatedKey] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [pendingId, setPendingId] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<APIKeyCreateValues>({
    resolver: zodResolver(apiKeyCreateSchema),
    defaultValues: { name: "", role: "analyst" },
  });

  const submit = async (values: APIKeyCreateValues) => {
    setFormError(null);
    try {
      const result = await getBrowserApi().apiKeys.create(values);
      setCreatedKey(result.key);
      notify("API key dibuat. Plaintext key hanya ditampilkan sekali.", "success");
      reset({ name: "", role: values.role });
      await queryClient.invalidateQueries({ queryKey: queryKeys.apiKeys.all() });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = apiKeyFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  const revoke = async (key: APIKey) => {
    setPendingId(key.id);
    try {
      await getBrowserApi().apiKeys.revoke(key.id);
      notify("API key dicabut.", "success");
      await queryClient.invalidateQueries({ queryKey: queryKeys.apiKeys.all() });
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingId(null);
    }
  };

  const copyKey = async () => {
    if (!createdKey) {
      return;
    }
    try {
      await navigator.clipboard.writeText(createdKey);
      notify("Key disalin ke clipboard.", "success");
    } catch {
      notify("Clipboard tidak tersedia. Salin key secara manual.", "warning");
    }
  };

  const columns: ColumnDef<APIKey, unknown>[] = [
    {
      id: "name",
      header: "API key",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600 }}>{row.original.name}</Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {row.original.id}
          </Typography>
        </Box>
      ),
    },
    {
      id: "role",
      header: "Role",
      cell: ({ row }) => row.original.role,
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
      id: "created",
      header: "Dibuat",
      cell: ({ row }) => (
        <Typography variant="caption" color="text.secondary">
          {formatDateTime(row.original.created_at)}
        </Typography>
      ),
    },
    {
      id: "actions",
      header: "Aksi",
      cell: ({ row }) =>
        row.original.status === "active" ? (
          <Button
            variant="outlined"
            size="small"
            color="error"
            loading={pendingId === row.original.id}
            disabled={pendingId !== null}
            onClick={() => {
              void revoke(row.original);
            }}
            sx={{ px: 1.25, fontSize: "0.875rem" }}
          >
            Revoke
          </Button>
        ) : (
          "-"
        ),
    },
  ];

  return (
    <Stack spacing={2.5}>
      {createdKey ? (
        <Alert
          severity="success"
          variant="outlined"
          action={
            <Button color="inherit" size="small" onClick={() => void copyKey()}>
              Salin
            </Button>
          }
        >
          <Typography variant="body2" sx={{ fontWeight: 600 }}>
            Plaintext key (hanya tampil sekali)
          </Typography>
          <Typography
            component="code"
            sx={{ display: "block", mt: 0.5, fontFamily: fontFamilies.mono, wordBreak: "break-all" }}
          >
            {createdKey}
          </Typography>
        </Alert>
      ) : null}

      {keysQuery.isPending ? (
        <TableSkeleton rows={3} columns={5} />
      ) : keysQuery.isError ? (
        <QueryErrorNotice message="API keys tidak dapat dimuat." onRetry={() => { void keysQuery.refetch(); }} />
      ) : (
        <DataTable
          columns={columns}
          data={keysQuery.data.data}
          getRowId={(row) => row.id}
          dense
          ariaLabel="API keys"
          minWidth={760}
          emptyState={
            <Typography variant="body2" color="text.secondary">
              Belum ada API key.
            </Typography>
          }
        />
      )}

      <Paper component="section" aria-label="Buat API key" sx={{ p: 2.5 }}>
        <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
          Buat API key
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
                gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 260px))" },
                gap: 1.5,
              }}
            >
              <FormTextField
                control={control}
                name="name"
                label="Nama key"
                fullWidth
                disabled={isSubmitting}
              />
              <FormTextField
                control={control}
                name="role"
                label="Role"
                select
                fullWidth
                disabled={isSubmitting}
              >
                <MenuItem value="analyst">analyst</MenuItem>
                <MenuItem value="supervisor">supervisor</MenuItem>
                <MenuItem value="admin">admin</MenuItem>
              </FormTextField>
            </Box>
            <Box>
              <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
                Buat API key
              </Button>
            </Box>
          </Stack>
        </Box>
      </Paper>
    </Stack>
  );
}
