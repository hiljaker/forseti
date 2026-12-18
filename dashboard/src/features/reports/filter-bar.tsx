"use client";

import Box from "@mui/material/Box";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import { useState, type FormEvent } from "react";

import type { Period, ProviderAccount } from "@/api/client";
import { FilterActions } from "@/components/forms/filter-actions";
import { layerLabel } from "@/lib/domain/status";
import { formatDateRange } from "@/lib/format/date";

import {
  reportLayerValues,
  type ReportsQuery,
} from "./filters";

type ReportsFilterDraft = {
  period_id: string;
  provider_account_id: string;
  layer: string;
};

export function ReportsFilterBar({
  query,
  periods,
  providerAccounts,
  onApply,
  onReset,
}: {
  query: ReportsQuery;
  periods: Period[];
  providerAccounts: ProviderAccount[];
  onApply: (next: {
    period_id?: string | undefined;
    provider_account_id?: string | undefined;
    layer?: string | undefined;
  }) => void;
  onReset: () => void;
}) {
  const [draft, setDraft] = useState<ReportsFilterDraft>({
    period_id: query.period_id ?? "",
    provider_account_id: query.provider_account_id ?? "",
    layer: query.layer ?? "",
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const layer = reportLayerValues.find((value) => value === draft.layer);
    onApply({
      period_id: draft.period_id || undefined,
      provider_account_id: draft.provider_account_id || undefined,
      layer,
    });
  };

  const hasActiveFilter = Boolean(query.period_id || query.provider_account_id || query.layer);

  return (
    <Paper
      component="form"
      noValidate
      onSubmit={handleSubmit}
      aria-label="Filter laporan"
      sx={{ p: { xs: 2, md: 2.25 } }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: {
            xs: "1fr",
            sm: "repeat(2, minmax(0, 1fr))",
            lg: "repeat(3, minmax(0, 220px)) auto",
          },
          gap: 1.5,
          alignItems: "center",
        }}
      >
        <TextField
          select
          label="Periode"
          value={draft.period_id}
          onChange={(event) =>
            setDraft((previous) => ({ ...previous, period_id: event.target.value }))
          }
          fullWidth
        >
          <MenuItem value="">Semua periode</MenuItem>
          {periods.map((period) => (
            <MenuItem key={period.id} value={period.id}>
              {formatDateRange(period.start_date, period.end_date)}
            </MenuItem>
          ))}
        </TextField>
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
          label="Layer"
          value={draft.layer}
          onChange={(event) =>
            setDraft((previous) => ({ ...previous, layer: event.target.value }))
          }
          fullWidth
        >
          <MenuItem value="">Semua layer</MenuItem>
          {reportLayerValues.map((value) => (
            <MenuItem key={value} value={value}>
              {layerLabel(value)}
            </MenuItem>
          ))}
        </TextField>
        <FilterActions onReset={onReset} isResetDisabled={!hasActiveFilter} />
      </Box>
    </Paper>
  );
}
