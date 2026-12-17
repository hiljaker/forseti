"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import type { ExceptionActionRequest } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import {
  exceptionReasonCodes,
  exceptionResolutionTypes,
  resolutionTypeLabels,
} from "@/lib/domain/reasons";
import { useSnackbar } from "@/providers/snackbar-provider";

import {
  exceptionResolutionSchema,
  parseEvidenceObject,
  type ExceptionResolutionValues,
} from "./resolution-schema";

const formFields = ["resolution_type", "reason_code", "note", "evidence"] as const;

export function ExceptionResolutionForm({
  exceptionId,
  defaultReasonCode,
  onCompleted,
}: {
  exceptionId: string;
  defaultReasonCode: string;
  onCompleted: () => void;
}) {
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const [pendingMode, setPendingMode] = useState<"action" | "approval" | null>(null);

  const defaultReason = exceptionReasonCodes.find((code) => code === defaultReasonCode) ?? "";
  const {
    control,
    handleSubmit,
    setError,
    watch,
    formState: { isSubmitting },
  } = useForm<ExceptionResolutionValues>({
    resolver: zodResolver(exceptionResolutionSchema),
    defaultValues: {
      resolution_type: "accept_variance",
      reason_code: defaultReason,
      note: "",
      evidence: "",
    },
  });

  // react-hooks/incompatible-library: RHF watch is required to react to resolution_type changes.
  // eslint-disable-next-line react-hooks/incompatible-library
  const resolutionType = watch("resolution_type");
  const busy = isSubmitting || pendingMode !== null;

  const submit = async (values: ExceptionResolutionValues, requestApproval: boolean) => {
    setFormError(null);
    setPendingMode(requestApproval ? "approval" : "action");
    try {
      const evidence = parseEvidenceObject(values.evidence);
      const payload: ExceptionActionRequest = {
        resolution_type: values.resolution_type,
        reason_code: values.reason_code,
        note: values.note,
        ...(evidence ? { evidence } : {}),
      };
      const result = requestApproval
        ? await getBrowserApi().exceptions.requestApproval(exceptionId, payload)
        : await getBrowserApi().exceptions.submitAction(exceptionId, payload);
      if (result.approval_id) {
        notify("Resolusi dikirim dan menunggu approval supervisor.", "info");
      } else {
        notify("Resolution diterapkan pada exception.", "success");
      }
      onCompleted();
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = formFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) {
        setFormError(apiError.message);
      }
    } finally {
      setPendingMode(null);
    }
  };

  const submitAction = handleSubmit((values) => submit(values, false));
  const submitApproval = handleSubmit((values) => submit(values, true));

  return (
    <Paper component="section" aria-label="Form resolusi exception" sx={{ p: 2.5 }}>
      <Typography variant="h3" component="h2">
        Resolution
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
        Resolution yang membutuhkan approval akan mengubah status menjadi menunggu approval.
        Escalate memindahkan exception ke in review.
      </Typography>

      <Box component="form" noValidate onSubmit={submitAction} sx={{ mt: 2 }}>
        <Stack spacing={2}>
          {formError ? (
            <Alert severity="error" variant="outlined" role="alert">
              {formError}
            </Alert>
          ) : null}

          <Box
            sx={{
              display: "grid",
              gridTemplateColumns: { xs: "1fr", sm: "repeat(2, minmax(0, 1fr))" },
              gap: 2,
            }}
          >
            <FormTextField
              control={control}
              name="resolution_type"
              label="Resolution type"
              select
              fullWidth
              disabled={busy}
            >
              {exceptionResolutionTypes.map((value) => (
                <MenuItem key={value} value={value}>
                  {resolutionTypeLabels[value]}
                </MenuItem>
              ))}
            </FormTextField>
            <FormTextField
              control={control}
              name="reason_code"
              label="Reason code"
              select
              fullWidth
              disabled={busy}
            >
              <MenuItem value="" disabled>
                Pilih reason code
              </MenuItem>
              {exceptionReasonCodes.map((value) => (
                <MenuItem key={value} value={value}>
                  {value}
                </MenuItem>
              ))}
            </FormTextField>
          </Box>

          <FormTextField
            control={control}
            name="note"
            label="Catatan"
            multiline
            minRows={2}
            fullWidth
            placeholder="Jelaskan alasan keputusan"
            disabled={busy}
          />
          <FormTextField
            control={control}
            name="evidence"
            label="Evidence (JSON object)"
            multiline
            minRows={3}
            fullWidth
            placeholder={'{"bank_entry_id":"..."}'}
            helperText={
              resolutionType === "escalate"
                ? "Opsional untuk escalate. Jika diisi, wajib objek JSON."
                : "Wajib objek JSON non-kosong untuk resolution yang menutup exception."
            }
            disabled={busy}
          />

          <Stack direction={{ xs: "column", sm: "row" }} spacing={1.25}>
            <Button type="submit" variant="contained" loading={pendingMode === "action"} disabled={busy}>
              Kirim resolusi
            </Button>
            <Button
              type="button"
              variant="outlined"
              loading={pendingMode === "approval"}
              disabled={busy || resolutionType === "escalate"}
              onClick={() => {
                void submitApproval();
              }}
            >
              Minta approval
            </Button>
          </Stack>
          {resolutionType === "escalate" ? (
            <Typography variant="caption" color="text.secondary">
              Escalate tidak memerlukan approval; gunakan Kirim resolusi.
            </Typography>
          ) : null}
        </Stack>
      </Box>
    </Paper>
  );
}
