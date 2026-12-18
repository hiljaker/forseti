"use client";

import Box from "@mui/material/Box";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import { useState, type FormEvent } from "react";

import { FilterActions } from "@/components/forms/filter-actions";
import { importSourceLabel, importStatusLabel } from "@/lib/domain/status";

import {
  ingestionSourceValues,
  ingestionStatusValues,
  type IngestionQueueQuery,
} from "./filters";

type IngestionFilterDraft = {
  status: string;
  source_type: string;
};

export function IngestionFilterBar({
  query,
  onApply,
  onReset,
}: {
  query: IngestionQueueQuery;
  onApply: (next: { status?: string | undefined; source_type?: string | undefined }) => void;
  onReset: () => void;
}) {
  const [draft, setDraft] = useState<IngestionFilterDraft>({
    status: query.status ?? "",
    source_type: query.source_type ?? "",
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    onApply({
      status: ingestionStatusValues.find((value) => value === draft.status),
      source_type: ingestionSourceValues.find((value) => value === draft.source_type),
    });
  };

  const hasActiveFilter = Boolean(query.status || query.source_type);

  return (
    <Paper
      component="form"
      noValidate
      onSubmit={handleSubmit}
      aria-label="Filter import"
      sx={{ p: { xs: 2, md: 2.25 } }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: {
            xs: "1fr",
            sm: "repeat(2, minmax(0, 220px))",
            lg: "minmax(0, 220px) minmax(0, 220px) auto",
          },
          gap: 1.5,
          alignItems: "center",
        }}
      >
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
          {ingestionStatusValues.map((value) => (
            <MenuItem key={value} value={value}>
              {importStatusLabel(value)}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          label="Source type"
          value={draft.source_type}
          onChange={(event) =>
            setDraft((previous) => ({ ...previous, source_type: event.target.value }))
          }
          fullWidth
        >
          <MenuItem value="">Semua source</MenuItem>
          {ingestionSourceValues.map((value) => (
            <MenuItem key={value} value={value}>
              {importSourceLabel(value)}
            </MenuItem>
          ))}
        </TextField>
        <FilterActions onReset={onReset} isResetDisabled={!hasActiveFilter} />
      </Box>
    </Paper>
  );
}
