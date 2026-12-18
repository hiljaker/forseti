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
import type { ExceptionReopenRequest } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import { useSnackbar } from "@/providers/snackbar-provider";

import {
  exceptionReopenSchema,
  parseEvidenceObject,
  type ExceptionReopenValues,
} from "./resolution-schema";

const reopenFields = ["reason", "evidence"] as const;

export function ExceptionReopenForm({
  exceptionId,
  onCompleted,
}: {
  exceptionId: string;
  onCompleted: () => void;
}) {
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const [isPending, setIsPending] = useState(false);
  const {
    control,
    handleSubmit,
    setError,
    reset,
  } = useForm<ExceptionReopenValues>({
    resolver: zodResolver(exceptionReopenSchema),
    defaultValues: { reason: "", evidence: "" },
  });

  const submit = async (values: ExceptionReopenValues) => {
    setFormError(null);
    setIsPending(true);
    try {
      const evidence = parseEvidenceObject(values.evidence);
      const payload: ExceptionReopenRequest = {
        reason: values.reason,
        ...(evidence ? { evidence } : {}),
      };
      await getBrowserApi().exceptions.reopen(exceptionId, payload);
      notify("Permintaan reopen dikirim dan menunggu approval supervisor.", "info");
      reset();
      onCompleted();
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = reopenFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) {
        setFormError(apiError.message);
      }
    } finally {
      setIsPending(false);
    }
  };

  return (
    <Paper component="section" aria-label="Form reopen exception" sx={{ p: 2.5 }}>
      <Typography variant="h3" component="h2">
        Reopen exception
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
        Reopen membutuhkan approval. Status exception baru berubah setelah approval disetujui.
      </Typography>
      <Box
        component="form"
        noValidate
        onSubmit={handleSubmit((values) => {
          void submit(values);
        })}
        sx={{ mt: 2 }}
      >
        <Stack spacing={2}>
          {formError ? (
            <Alert severity="error" variant="outlined" role="alert">
              {formError}
            </Alert>
          ) : null}
          <FormTextField
            control={control}
            name="reason"
            label="Alasan reopen"
            multiline
            minRows={2}
            fullWidth
            disabled={isPending}
          />
          <FormTextField
            control={control}
            name="evidence"
            label="Evidence (JSON object, opsional)"
            multiline
            minRows={2}
            fullWidth
            disabled={isPending}
          />
          <Box>
            <Button type="submit" variant="contained" loading={isPending} disabled={isPending}>
              Ajukan reopen
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}
