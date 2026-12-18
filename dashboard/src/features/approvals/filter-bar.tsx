"use client";

import Box from "@mui/material/Box";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import { useState, type FormEvent } from "react";

import { FilterActions } from "@/components/forms/filter-actions";

import {
  approvalEntityFilters,
  approvalStatusFilters,
  type ApprovalEntityFilter,
  type ApprovalQueueQuery,
  type ApprovalStatusFilter,
} from "./filters";

type ApprovalFilterDraft = {
  entity_type: ApprovalEntityFilter | "";
  status: ApprovalStatusFilter;
};

export function ApprovalFilterBar({
  query,
  onApply,
  onReset,
}: {
  query: ApprovalQueueQuery;
  onApply: (next: {
    entity_type?: ApprovalEntityFilter | undefined;
    status: ApprovalStatusFilter;
  }) => void;
  onReset: () => void;
}) {
  const [draft, setDraft] = useState<ApprovalFilterDraft>({
    entity_type: query.entity_type ?? "",
    status: query.status,
  });

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const entityType = approvalEntityFilters.find((item) => item.value === draft.entity_type)?.value;
    const status =
      approvalStatusFilters.find((item) => item.value === draft.status)?.value ?? "pending";
    onApply({
      ...(entityType ? { entity_type: entityType } : {}),
      status,
    });
  };

  const hasActiveFilter = Boolean(query.entity_type) || query.status !== "pending";

  return (
    <Paper
      component="form"
      noValidate
      onSubmit={handleSubmit}
      aria-label="Filter approval"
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
          label="Entity type"
          value={draft.entity_type}
          onChange={(event) => {
            const entityType =
              approvalEntityFilters.find((item) => item.value === event.target.value)?.value ?? "";
            setDraft((previous) => ({ ...previous, entity_type: entityType }));
          }}
          fullWidth
        >
          <MenuItem value="">Semua entity</MenuItem>
          {approvalEntityFilters.map((item) => (
            <MenuItem key={item.value} value={item.value}>
              {item.label}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          label="Status"
          value={draft.status}
          onChange={(event) => {
            const status = approvalStatusFilters.find(
              (item) => item.value === event.target.value,
            )?.value;
            if (status) {
              setDraft((previous) => ({ ...previous, status }));
            }
          }}
          fullWidth
        >
          {approvalStatusFilters.map((item) => (
            <MenuItem key={item.value} value={item.value}>
              {item.label}
            </MenuItem>
          ))}
        </TextField>
        <FilterActions onReset={onReset} isResetDisabled={!hasActiveFilter} />
      </Box>
    </Paper>
  );
}
