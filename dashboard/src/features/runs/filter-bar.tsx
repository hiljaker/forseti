"use client";

import Box from "@mui/material/Box";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import { useState, type FormEvent } from "react";

import type { ProviderAccount } from "@/api/client";
import { FilterActions } from "@/components/forms/filter-actions";
import { runStatusLabel } from "@/lib/domain/status";

import {
  runStatusValues,
  type RunsQueueQuery,
} from "./filters";

type RunsFilterDraft = {
  provider_account_id: string;
  status: string;
};

export function RunsFilterBar({
  query,
  providerAccounts,
  onApply,
  onReset,
}: {
  query: RunsQueueQuery;
  providerAccounts: ProviderAccount[];
  onApply: (next: {
    provider_account_id?: string | undefined;
    status?: string | undefined;
  }) => void;
  onReset: () => void;
}) {
  const [draft, setDraft] = useState<RunsFilterDraft>({
    provider_account_id: query.provider_account_id ?? "",
    status: query.status ?? "",
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    onApply({
      provider_account_id: draft.provider_account_id || undefined,
      status: runStatusValues.find((value) => value === draft.status),
    });
  };

  const hasActiveFilter = Boolean(query.provider_account_id || query.status);

  return (
    <Paper
      component="form"
      noValidate
      onSubmit={handleSubmit}
      aria-label="Filter runs"
      sx={{ p: { xs: 2, md: 2.25 } }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: {
            xs: "1fr",
            sm: "repeat(2, minmax(0, 240px))",
            lg: "minmax(0, 240px) minmax(0, 240px) auto",
          },
          gap: 1.5,
          alignItems: "center",
        }}
      >
        <TextField
          select
          label="Provider account"
          value={draft.provider_account_id}
          onChange={(event) =>
            setDraft((previous) => ({
              ...previous,
              provider_account_id: event.target.value,
            }))
          }
          fullWidth
        >
          <MenuItem value="">Semua provider</MenuItem>
          {providerAccounts.map((account) => (
            <MenuItem key={account.id} value={account.id}>
              {account.name}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          label="Status"
          value={draft.status}
          onChange={(event) =>
            setDraft((previous) => ({ ...previous, status: event.target.value }))
          }
          fullWidth
        >
          <MenuItem value="">Semua status</MenuItem>
          {runStatusValues.map((value) => (
            <MenuItem key={value} value={value}>
              {runStatusLabel(value)}
            </MenuItem>
          ))}
        </TextField>
        <FilterActions onReset={onReset} isResetDisabled={!hasActiveFilter} />
      </Box>
    </Paper>
  );
}
