"use client";

import Box from "@mui/material/Box";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import { useState, type FormEvent } from "react";

import { FilterActions } from "@/components/forms/filter-actions";
import { periodStatusLabel } from "@/lib/domain/status";

import {
  periodStatusValues,
  type PeriodsQueueQuery,
} from "./filters";

export function PeriodsFilterBar({
  query,
  onApply,
  onReset,
}: {
  query: PeriodsQueueQuery;
  onApply: (next: PeriodsQueueQuery) => void;
  onReset: () => void;
}) {
  const [status, setStatus] = useState(query.status ?? "");

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const nextStatus = periodStatusValues.find((value) => value === status);
    onApply({ status: nextStatus });
  };

  return (
    <Paper
      component="form"
      noValidate
      onSubmit={handleSubmit}
      aria-label="Filter periode"
      sx={{ p: { xs: 2, md: 2.25 } }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", sm: "minmax(0, 220px) auto" },
          gap: 1.5,
          alignItems: "center",
        }}
      >
        <TextField
          select
          label="Status"
          value={status}
          onChange={(event) => setStatus(event.target.value)}
          fullWidth
        >
          <MenuItem value="">Semua status</MenuItem>
          {periodStatusValues.map((value) => (
            <MenuItem key={value} value={value}>
              {periodStatusLabel(value)}
            </MenuItem>
          ))}
        </TextField>
        <FilterActions onReset={onReset} isResetDisabled={!query.status} />
      </Box>
    </Paper>
  );
}
