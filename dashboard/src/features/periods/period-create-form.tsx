"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import { useSnackbar } from "@/providers/snackbar-provider";

import { periodCreateSchema, type PeriodCreateValues } from "./period-create-schema";

const periodFields = ["start_date", "end_date"] as const;

export function PeriodCreateForm({ onCreated }: { onCreated: () => void }) {
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    reset,
    setError,
    formState: { isSubmitting },
  } = useForm<PeriodCreateValues>({
    resolver: zodResolver(periodCreateSchema),
    defaultValues: { start_date: "", end_date: "" },
  });

  const submit = async (values: PeriodCreateValues) => {
    setFormError(null);
    try {
      const created = await getBrowserApi().periods.create({
        start_date: values.start_date,
        end_date: values.end_date,
        timezone: "GMT+7",
      });
      notify("Periode baru dibuat berstatus open.", "success");
      reset();
      void created;
      onCreated();
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = periodFields.find((name) => name === fieldError.field);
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
    <Paper component="section" aria-label="Buat periode" sx={{ p: 2.5 }}>
      <Typography variant="h3" component="h2">
        Buat periode
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, mb: 2 }}>
        Periode memakai zona waktu GMT+7 dan tidak boleh overlap dengan periode lain.
        Periode harian memakai tanggal mulai sama dengan tanggal selesai.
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
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 220px))" },
              gap: 2,
            }}
          >
            <FormTextField
              control={control}
              name="start_date"
              label="Tanggal mulai"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <FormTextField
              control={control}
              name="end_date"
              label="Tanggal selesai"
              type="date"
              fullWidth
              disabled={isSubmitting}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Box>
          <Box>
            <Button type="submit" variant="contained" loading={isSubmitting} disabled={isSubmitting}>
              Buat periode
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}
