"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import CircularProgress from "@mui/material/CircularProgress";
import Stack from "@mui/material/Stack";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import { normalizeApiError } from "@/api/http";
import { FormTextField } from "@/components/forms/form-text-field";
import { loginSchema, type LoginValues } from "@/lib/validation/schemas";

type LoginFormProps = {
  redirectTo: string;
};

const loginFieldNames = ["organization_slug", "email", "password"] as const;

function loginErrorMessage(status: number, code: string, fallback: string): string {
  if (status === 401) {
    return "Slug organisasi, email, atau password tidak sesuai.";
  }
  if (status === 403 && code === "ACCOUNT_PENDING") {
    return "Permintaan bergabung Anda menunggu persetujuan Admin organisasi.";
  }
  if (status === 429) {
    return "Terlalu banyak percobaan masuk. Coba lagi beberapa saat lagi.";
  }
  return fallback;
}

export function LoginForm({ redirectTo }: LoginFormProps) {
  const router = useRouter();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    setError,
    formState: { isSubmitting },
  } = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      organization_slug: "",
      email: "",
      password: "",
    },
  });

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null);
    try {
      await getBrowserApi().auth.login(values);
      router.replace(redirectTo);
      router.refresh();
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mappedFieldError = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = loginFieldNames.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mappedFieldError = true;
        }
      }
      if (!mappedFieldError) {
        setFormError(loginErrorMessage(apiError.status, apiError.code, apiError.message));
      }
    }
  });

  return (
    <Box component="form" noValidate onSubmit={onSubmit} aria-label="Form login">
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
          autoComplete="current-password"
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
          sx={{ mt: 0.5 }}
        >
          {isSubmitting ? "Memeriksa kredensial..." : "Masuk"}
        </Button>
      </Stack>
    </Box>
  );
}
