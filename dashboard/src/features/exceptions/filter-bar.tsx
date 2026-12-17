"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import { useState, type FormEvent } from "react";

import {
  exceptionLayerValues,
  exceptionSeverityValues,
  exceptionSortOptions,
  exceptionStatusValues,
  type ExceptionQueueQuery,
  type ExceptionSort,
} from "./filters";

type ExceptionFilterBarProps = {
  query: ExceptionQueueQuery;
  currentUserId: string;
  onApply: (next: ExceptionQueueQuery) => void;
};

type DraftFilters = {
  layer: string;
  type: string;
  severity: string;
  status: string;
  assignee_id: string;
  sort: ExceptionSort;
};

export function ExceptionFilterBar({ query, currentUserId, onApply }: ExceptionFilterBarProps) {
  const [draft, setDraft] = useState<DraftFilters>({
    layer: query.layer ?? "",
    type: query.type ?? "",
    severity: query.severity ?? "",
    status: query.status ?? "",
    assignee_id: query.assignee_id ?? "",
    sort: query.sort,
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    onApply({
      layer: draft.layer || undefined,
      type: draft.type.trim().toLowerCase() || undefined,
      severity: draft.severity || undefined,
      status: draft.status || undefined,
      assignee_id: draft.assignee_id || undefined,
      cursor: undefined,
      sort: draft.sort,
    });
  };

  const handleReset = () => {
    onApply({ sort: "newest" });
  };

  const assigneeIsOther = draft.assignee_id !== "" && draft.assignee_id !== currentUserId;

  return (
    <Paper
      component="form"
      onSubmit={handleSubmit}
      aria-label="Filter exception"
      sx={{ p: 2 }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: {
            xs: "1fr",
            sm: "repeat(2, minmax(0, 1fr))",
            lg: "1.4fr repeat(5, minmax(0, 1fr)) auto",
          },
          gap: 1.5,
          alignItems: "start",
        }}
      >
        <TextField
          label="Tipe / reason"
          placeholder="contoh: amount_mismatch"
          value={draft.type}
          onChange={(event) => setDraft((prev) => ({ ...prev, type: event.target.value }))}
          fullWidth
        />
        <TextField
          select
          label="Layer"
          value={draft.layer}
          onChange={(event) => setDraft((prev) => ({ ...prev, layer: event.target.value }))}
          fullWidth
        >
          <MenuItem value="">Semua layer</MenuItem>
          {exceptionLayerValues.map((value) => (
            <MenuItem key={value} value={value}>
              {value}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          label="Severity"
          value={draft.severity}
          onChange={(event) => setDraft((prev) => ({ ...prev, severity: event.target.value }))}
          fullWidth
        >
          <MenuItem value="">Semua severity</MenuItem>
          {exceptionSeverityValues.map((value) => (
            <MenuItem key={value} value={value}>
              {value}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          label="Status"
          value={draft.status}
          onChange={(event) => setDraft((prev) => ({ ...prev, status: event.target.value }))}
          fullWidth
        >
          <MenuItem value="">Semua status</MenuItem>
          {exceptionStatusValues.map((value) => (
            <MenuItem key={value} value={value}>
              {value}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          label="Assignee"
          value={draft.assignee_id}
          onChange={(event) => setDraft((prev) => ({ ...prev, assignee_id: event.target.value }))}
          fullWidth
        >
          <MenuItem value="">Semua</MenuItem>
          <MenuItem value={currentUserId}>Saya</MenuItem>
          {assigneeIsOther ? (
            <MenuItem value={draft.assignee_id}>
              {draft.assignee_id.slice(0, 8)}...
            </MenuItem>
          ) : null}
        </TextField>
        <TextField
          select
          label="Urutkan"
          value={draft.sort}
          onChange={(event) => {
            const option = exceptionSortOptions.find((item) => item.value === event.target.value);
            if (option) {
              setDraft((prev) => ({ ...prev, sort: option.value }));
            }
          }}
          fullWidth
        >
          {exceptionSortOptions.map((option) => (
            <MenuItem key={option.value} value={option.value}>
              {option.label}
            </MenuItem>
          ))}
        </TextField>
        <Box
          sx={{
            display: "flex",
            gap: 1,
            alignItems: "center",
            minHeight: 40,
            flexWrap: "wrap",
          }}
        >
          <Button type="submit" variant="contained" size="small">
            Terapkan
          </Button>
          <Button type="button" variant="text" size="small" onClick={handleReset}>
            Reset
          </Button>
        </Box>
      </Box>
    </Paper>
  );
}
