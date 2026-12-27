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
import type { ExpectedWindow, MatchingRule } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { DataTable, TableSkeleton } from "@/components/data/data-table";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { FormTextField } from "@/components/forms/form-text-field";
import { layerLabel } from "@/lib/domain/status";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";
import { fontFamilies } from "@/theme/tokens";

import {
  expectedWindowCreateSchema,
  matchingRuleCreateSchema,
  parseRuleConditions,
  type ExpectedWindowCreateValues,
  type MatchingRuleCreateValues,
} from "./schemas";

const windowFields = ["provider_account_id", "payment_method", "window_days", "effective_from"] as const;
const ruleFields = ["layer", "name", "priority", "match_type", "tolerance_minor", "conditions"] as const;

function WindowCreateForm({
  providers,
  today,
}: {
  providers: { id: string; name: string; provider_code: string }[];
  today: string;
}) {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<ExpectedWindowCreateValues>({
    resolver: zodResolver(expectedWindowCreateSchema),
    defaultValues: {
      provider_account_id: providers[0]?.id ?? "",
      payment_method: "va",
      window_days: "2",
      effective_from: today,
    },
  });

  const submit = async (values: ExpectedWindowCreateValues) => {
    setFormError(null);
    try {
      await getBrowserApi().configuration.createExpectedWindow({
        provider_account_id: values.provider_account_id,
        payment_method: values.payment_method,
        window_days: Number(values.window_days),
        effective_from: values.effective_from,
      });
      notify("Expected window versi baru dibuat.", "success");
      reset({
        provider_account_id: values.provider_account_id,
        payment_method: values.payment_method,
        window_days: values.window_days,
        effective_from: today,
      });
      await queryClient.invalidateQueries({
        queryKey: queryKeys.configuration.expectedWindows(),
      });
      await queryClient.invalidateQueries({ queryKey: queryKeys.configuration.matchingRules() });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = windowFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Buat expected window" sx={{ p: 2.5 }}>
      <Typography variant="h4" component="h3" sx={{ mb: 1.5 }}>
        Tambah versi expected window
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
            <FormTextField control={control} name="provider_account_id" label="Provider account" select fullWidth disabled={isSubmitting}>
              {providers.map((provider) => (
                <MenuItem key={provider.id} value={provider.id}>
                  {provider.name} · {provider.provider_code}
                </MenuItem>
              ))}
            </FormTextField>
            <FormTextField control={control} name="payment_method" label="Payment method" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="window_days" label="Window days" fullWidth disabled={isSubmitting} />
            <FormTextField
              control={control}
              name="effective_from"
              label="Effective from (hari ini GMT+7)"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
              Simpan window
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

function RuleCreateForm() {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<MatchingRuleCreateValues>({
    resolver: zodResolver(matchingRuleCreateSchema),
    defaultValues: {
      layer: "payment",
      name: "",
      priority: "1",
      match_type: "exact",
      tolerance_minor: "0",
      conditions: "[]",
    },
  });

  const submit = async (values: MatchingRuleCreateValues) => {
    setFormError(null);
    const conditions = parseRuleConditions(values.conditions);
    if (!conditions) {
      setError("conditions", { type: "manual", message: "Harus array JSON valid." });
      return;
    }
    try {
      await getBrowserApi().configuration.createMatchingRule({
        layer: values.layer,
        name: values.name,
        priority: Number(values.priority),
        match_type: values.match_type,
        tolerance_minor: Number(values.tolerance_minor),
        conditions,
      });
      notify("Matching rule versi baru dibuat.", "success");
      reset({
        layer: values.layer,
        name: "",
        priority: values.priority,
        match_type: values.match_type,
        tolerance_minor: values.tolerance_minor,
        conditions: "[]",
      });
      await queryClient.invalidateQueries({ queryKey: queryKeys.configuration.matchingRules() });
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = ruleFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Buat matching rule" sx={{ p: 2.5 }}>
      <Typography variant="h4" component="h3" sx={{ mb: 1.5 }}>
        Tambah versi matching rule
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
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))", lg: "repeat(5, minmax(0, 1fr))" },
              gap: 1.5,
            }}
          >
            <FormTextField control={control} name="layer" label="Layer" select fullWidth disabled={isSubmitting}>
              <MenuItem value="payment">payment</MenuItem>
              <MenuItem value="settlement">settlement</MenuItem>
              <MenuItem value="bank">bank</MenuItem>
            </FormTextField>
            <FormTextField control={control} name="name" label="Nama rule" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="priority" label="Priority" fullWidth disabled={isSubmitting} />
            <FormTextField control={control} name="match_type" label="Match type" select fullWidth disabled={isSubmitting}>
              <MenuItem value="exact">exact</MenuItem>
              <MenuItem value="group">group</MenuItem>
              <MenuItem value="candidate">candidate</MenuItem>
            </FormTextField>
            <FormTextField control={control} name="tolerance_minor" label="Tolerance minor" fullWidth disabled={isSubmitting} />
          </Box>
          <FormTextField
            control={control}
            name="conditions"
            label="Conditions (JSON array)"
            multiline
            minRows={2}
            fullWidth
            disabled={isSubmitting}
            placeholder={'[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1001"}]'}
          />
          <Box>
            <Button type="submit" variant="contained" size="small" loading={isSubmitting} disabled={isSubmitting}>
              Simpan rule
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

export function SettingsRulesWindowsSection({
  canWrite,
  today,
}: {
  canWrite: boolean;
  today: string;
}) {
  const queryClient = useQueryClient();
  const { notify } = useSnackbar();
  const queries = getBrowserQueries();
  const providerQuery = useQuery(queries.providerAccounts());
  const windowsQuery = useQuery(queries.expectedWindows({}));
  const rulesQuery = useQuery(queries.matchingRules());
  const [pendingId, setPendingId] = useState<string | null>(null);

  const providers = providerQuery.data?.data ?? [];
  const providerName = (id: string) => {
    const provider = providers.find((item) => item.id === id);
    return provider ? `${provider.name} (${provider.provider_code})` : id.slice(0, 8);
  };

  const toggleWindow = async (window: ExpectedWindow) => {
    setPendingId(window.id);
    try {
      await getBrowserApi().configuration.updateExpectedWindow(window.id, {
        status: window.status === "active" ? "inactive" : "active",
      });
      notify("Status expected window diperbarui.", "success");
      await queryClient.invalidateQueries({
        queryKey: queryKeys.configuration.expectedWindows(),
      });
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingId(null);
    }
  };

  const toggleRule = async (rule: MatchingRule) => {
    setPendingId(rule.id);
    try {
      await getBrowserApi().configuration.updateMatchingRule(rule.id, {
        status: rule.status === "active" ? "inactive" : "active",
      });
      notify("Status matching rule diperbarui.", "success");
      await queryClient.invalidateQueries({ queryKey: queryKeys.configuration.matchingRules() });
    } catch (error) {
      notify(normalizeApiError(error).message, "error");
    } finally {
      setPendingId(null);
    }
  };

  const windowColumns: ColumnDef<ExpectedWindow, unknown>[] = [
    {
      id: "provider",
      header: "Provider account",
      cell: ({ row }) => providerName(row.original.provider_account_id),
    },
    {
      id: "method",
      header: "Payment method",
      meta: { mono: true },
      cell: ({ row }) => row.original.payment_method,
    },
    {
      id: "version",
      header: "Versi",
      meta: { align: "right", mono: true },
      cell: ({ row }) => `v${row.original.version}`,
    },
    {
      id: "days",
      header: "Window days",
      meta: { align: "right", mono: true },
      cell: ({ row }) => row.original.window_days,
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
        canWrite ? (
          <Button
            variant="outlined"
            size="small"
            loading={pendingId === row.original.id}
            disabled={pendingId !== null}
            onClick={() => {
              void toggleWindow(row.original);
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

  const ruleColumns: ColumnDef<MatchingRule, unknown>[] = [
    {
      id: "rule",
      header: "Rule",
      cell: ({ row }) => (
        <Box>
          <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600 }}>
            {row.original.name}
          </Typography>
          <Typography variant="caption" color="text.secondary" className="mono">
            {layerLabel(row.original.layer)} · v{row.original.version} · priority {row.original.priority}
          </Typography>
        </Box>
      ),
    },
    {
      id: "type",
      header: "Match type",
      cell: ({ row }) => row.original.match_type,
    },
    {
      id: "tolerance",
      header: "Tolerance",
      meta: { align: "right", mono: true },
      cell: ({ row }) => row.original.tolerance_minor,
    },
    {
      id: "conditions",
      header: "Conditions",
      cell: ({ row }) => (
        <Typography
          variant="caption"
          className="mono"
          title={JSON.stringify(row.original.conditions)}
          sx={{ fontFamily: fontFamilies.mono }}
        >
          {JSON.stringify(row.original.conditions).slice(0, 64)}
        </Typography>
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
        canWrite ? (
          <Button
            variant="outlined"
            size="small"
            loading={pendingId === row.original.id}
            disabled={pendingId !== null}
            onClick={() => {
              void toggleRule(row.original);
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
      {!canWrite ? (
        <Alert severity="info" variant="outlined">
          Rule dan expected window hanya dapat diubah supervisor atau admin.
        </Alert>
      ) : null}

      <Box component="section">
        <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
          Expected windows
        </Typography>
        {windowsQuery.isPending ? (
          <TableSkeleton rows={3} columns={7} />
        ) : windowsQuery.isError ? (
          <QueryErrorNotice message="Expected windows tidak dapat dimuat." onRetry={() => { void windowsQuery.refetch(); }} />
        ) : (
          <DataTable
            columns={windowColumns}
            data={windowsQuery.data.data}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Expected windows"
            minWidth={860}
            emptyState={
              <Typography variant="body2" color="text.secondary">
                Belum ada expected window.
              </Typography>
            }
          />
        )}
        {canWrite && providers.length > 0 ? (
          <Box sx={{ mt: 2 }}>
            <WindowCreateForm providers={providers} today={today} />
          </Box>
        ) : null}
        {canWrite && providers.length === 0 ? (
          <Alert severity="info" variant="outlined" sx={{ mt: 2 }}>
            Buat provider account terlebih dahulu di tab Provider &amp; bank.
          </Alert>
        ) : null}
      </Box>

      <Box component="section">
        <Typography variant="h3" component="h3" sx={{ mb: 1.5 }}>
          Matching rules
        </Typography>
        {rulesQuery.isPending ? (
          <TableSkeleton rows={3} columns={6} />
        ) : rulesQuery.isError ? (
          <QueryErrorNotice message="Matching rules tidak dapat dimuat." onRetry={() => { void rulesQuery.refetch(); }} />
        ) : (
          <DataTable
            columns={ruleColumns}
            data={rulesQuery.data.data}
            getRowId={(row) => row.id}
            dense
            ariaLabel="Matching rules"
            minWidth={900}
            emptyState={
              <Typography variant="body2" color="text.secondary">
                Belum ada matching rule.
              </Typography>
            }
          />
        )}
        {canWrite ? (
          <Box sx={{ mt: 2 }}>
            <RuleCreateForm />
          </Box>
        ) : null}
      </Box>
    </Stack>
  );
}
