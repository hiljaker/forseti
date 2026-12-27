"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Checkbox from "@mui/material/Checkbox";
import CircularProgress from "@mui/material/CircularProgress";
import FormControlLabel from "@mui/material/FormControlLabel";
import FormHelperText from "@mui/material/FormHelperText";
import Stack from "@mui/material/Stack";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Controller, useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import {
  registerWorkspaceSchema,
  type RegisterWorkspaceValues,
} from "@/lib/validation/schemas";

const formFields = [
  "organization_name",
  "organization_slug",
  "name",
  "email",
  "password",
] as const;

function registerErrorMessage(status: number, fallback: string): string {
  if (status === 403) {
    return "Pendaftaran sedang ditutup.";
  }
  if (status === 409) {
    return "Slug organisasi sudah dipakai. Pilih slug lain.";
  }
  if (status === 429) {
    return "Terlalu banyak percobaan pendaftaran. Coba lagi beberapa saat lagi.";
  }
  return fallback;
}

export function WorkspaceCreateForm() {
  const router = useRouter();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    setError,
    formState: { isSubmitting },
  } = useForm<RegisterWorkspaceValues>({
    resolver: zodResolver(registerWorkspaceSchema),
    defaultValues: {
      organization_name: "",
      organization_slug: "",
      name: "",
      email: "",
      password: "",
      seed_demo_data: false,
    },
  });

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null);
    try {
      await getBrowserApi().auth.register(values);
      router.replace("/dashboard");
      router.refresh();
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
        setFormError(registerErrorMessage(apiError.status, apiError.message));
      }
    }
  });

  return (
    <Box component="form" noValidate onSubmit={onSubmit} aria-label="Form buat workspace">
      <Stack spacing={2}>
        {formError ? (
          <Alert severity="error" variant="outlined" role="alert">
            {formError}
          </Alert>
        ) : null}
        <FormTextField
          control={control}
          name="organization_name"
          label="Nama organisasi"
          autoComplete="organization"
          placeholder="contoh: Nusantara Demo"
          fullWidth
          disabled={isSubmitting}
        />
        <FormTextField
          control={control}
          name="organization_slug"
          label="Slug organisasi"
          autoComplete="off"
          placeholder="contoh: nusantara-demo"
          helperText="Dipakai saat login dan dibagikan ke anggota. Huruf kecil, angka, tanda hubung."
          fullWidth
          disabled={isSubmitting}
        />
        <FormTextField
          control={control}
          name="name"
          label="Nama Anda"
          autoComplete="name"
          fullWidth
          disabled={isSubmitting}
        />
        <FormTextField
          control={control}
          name="email"
          label="Email"
          type="email"
          autoComplete="email"
          fullWidth
          disabled={isSubmitting}
        />
        <FormTextField
          control={control}
          name="password"
          label="Password"
          type="password"
          autoComplete="new-password"
          helperText="Minimal 8 karakter."
          fullWidth
          disabled={isSubmitting}
        />
        <Controller
          control={control}
          name="seed_demo_data"
          render={({ field: { value, onChange, onBlur, ref, name } }) => (
            <Box>
              <FormControlLabel
                control={
                  <Checkbox
                    inputRef={ref}
                    name={name}
                    checked={value}
                    onChange={(event) => onChange(event.target.checked)}
                    onBlur={onBlur}
                    disabled={isSubmitting}
                  />
                }
                label="Isi workspace dengan data contoh sintetis"
              />
              <FormHelperText sx={{ mt: -0.5 }}>
                Menambahkan provider, bank, rule, periode Jan 2026, dan 20 expected
                payment agar dashboard dan panduan langsung terisi.
              </FormHelperText>
            </Box>
          )}
        />
        <Button
          type="submit"
          variant="contained"
          size="large"
          fullWidth
          disabled={isSubmitting}
          aria-busy={isSubmitting}
          startIcon={isSubmitting ? <CircularProgress size={14} color="inherit" /> : undefined}
        >
          {isSubmitting ? "Membuat workspace..." : "Buat workspace"}
        </Button>
      </Stack>
    </Box>
  );
}
