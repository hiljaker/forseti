"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import CircularProgress from "@mui/material/CircularProgress";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import {
  joinOrganizationSchema,
  type JoinOrganizationValues,
} from "@/lib/validation/schemas";

const formFields = ["organization_slug", "name", "email", "password"] as const;

export function JoinRequestForm() {
  const [submittedSlug, setSubmittedSlug] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    setError,
    formState: { isSubmitting },
  } = useForm<JoinOrganizationValues>({
    resolver: zodResolver(joinOrganizationSchema),
    defaultValues: {
      organization_slug: "",
      name: "",
      email: "",
      password: "",
    },
  });

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null);
    try {
      await getBrowserApi().auth.createJoinRequest(values);
      setSubmittedSlug(values.organization_slug.trim());
    } catch (error) {
      const apiError = normalizeApiError(error);
      if (apiError.status === 404) {
        setError("organization_slug", {
          type: "server",
          message: "Organisasi dengan slug ini tidak ditemukan.",
        });
        return;
      }
      if (apiError.status === 409) {
        setError("email", {
          type: "server",
          message: "Email sudah menjadi anggota atau masih menunggu persetujuan.",
        });
        return;
      }
      if (apiError.status === 403) {
        setFormError("Pendaftaran sedang ditutup.");
        return;
      }
      if (apiError.status === 429) {
        setFormError("Terlalu banyak percobaan pendaftaran. Coba lagi beberapa saat lagi.");
        return;
      }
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
    }
  });

  if (submittedSlug) {
    return (
      <Stack spacing={2}>
        <Alert severity="success" variant="outlined" role="status">
          Permintaan bergabung ke organisasi <strong>{submittedSlug}</strong> sudah
          dikirim. Anda bisa masuk setelah Admin organisasi menyetujui dan memilih role
          Anda.
        </Alert>
        <Typography variant="body2" color="text.secondary">
          <NextLink href="/login" className="link-accent">
            Kembali ke halaman masuk
          </NextLink>
        </Typography>
      </Stack>
    );
  }

  return (
    <Box
      component="form"
      noValidate
      onSubmit={onSubmit}
      aria-label="Form permintaan bergabung"
    >
      <Stack spacing={2}>
        {formError ? (
          <Alert severity="error" variant="outlined" role="alert">
            {formError}
          </Alert>
        ) : null}
        <FormTextField
          control={control}
          name="organization_slug"
          label="Slug organisasi"
          autoComplete="organization"
          placeholder="contoh: nus"
          helperText="Minta slug ini dari Admin organisasi yang ingin Anda ikuti."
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
          helperText="Minimal 8 karakter. Dipakai setelah permintaan disetujui."
          fullWidth
          disabled={isSubmitting}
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
          {isSubmitting ? "Mengirim permintaan..." : "Kirim permintaan bergabung"}
        </Button>
      </Stack>
    </Box>
  );
}
