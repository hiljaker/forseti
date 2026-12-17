"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import { useForm } from "react-hook-form";

import { FormTextField } from "@/components/forms/form-text-field";

import { auditFilterSchema, type AuditFilterValues } from "./audit-filter-schema";
import type { AuditQueueQuery } from "./filters";

export function AuditFilterBar({
  query,
  onApply,
}: {
  query: AuditQueueQuery;
  onApply: (next: AuditQueueQuery) => void;
}) {
  const {
    control,
    handleSubmit,
  } = useForm<AuditFilterValues>({
    resolver: zodResolver(auditFilterSchema),
    defaultValues: {
      entity_type: query.entity_type ?? "",
      entity_id: query.entity_id ?? "",
      actor_id: query.actor_id ?? "",
      action: query.action ?? "",
      from: query.from ?? "",
      to: query.to ?? "",
    },
  });

  const submit = (values: AuditFilterValues) => {
    onApply({
      entity_type: values.entity_type || undefined,
      entity_id: values.entity_id || undefined,
      actor_id: values.actor_id || undefined,
      action: values.action || undefined,
      from: values.from || undefined,
      to: values.to || undefined,
      cursor: undefined,
    });
  };

  return (
    <Paper
      component="form"
      noValidate
      onSubmit={handleSubmit(submit)}
      aria-label="Filter audit"
      sx={{ p: 2 }}
    >
      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: {
            xs: "1fr",
            sm: "repeat(2, minmax(0, 1fr))",
            lg: "repeat(3, minmax(0, 1fr))",
          },
          gap: 1.5,
        }}
      >
        <FormTextField
          control={control}
          name="entity_type"
          label="Entity type"
          placeholder="contoh: exception_case"
          fullWidth
        />
        <FormTextField
          control={control}
          name="entity_id"
          label="Entity ID (UUID)"
          fullWidth
        />
        <FormTextField
          control={control}
          name="actor_id"
          label="Actor ID (UUID)"
          fullWidth
        />
        <FormTextField
          control={control}
          name="action"
          label="Action"
          placeholder="contoh: exception.resolve"
          fullWidth
        />
        <FormTextField
          control={control}
          name="from"
          label="Dari tanggal"
          type="date"
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
        />
        <FormTextField
          control={control}
          name="to"
          label="Sampai tanggal"
          type="date"
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
        />
      </Box>
      <Stack direction="row" spacing={1} sx={{ mt: 1.5 }}>
        <Button type="submit" variant="contained" size="small">
          Terapkan
        </Button>
        <Button
          type="button"
          variant="text"
          size="small"
          onClick={() => onApply({})}
        >
          Reset
        </Button>
      </Stack>
    </Paper>
  );
}
