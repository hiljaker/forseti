"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";

import { getBrowserApi } from "@/api/browser";
import type { Organization } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { StatusDot } from "@/components/data/status-dot";
import { QueryErrorNotice } from "@/components/feedback/query-error-notice";
import { FormTextField } from "@/components/forms/form-text-field";
import { getBrowserQueries } from "@/lib/query/browser";
import { queryKeys } from "@/lib/query/keys";
import { useSnackbar } from "@/providers/snackbar-provider";

import { organizationUpdateSchema, type OrganizationUpdateValues } from "./schemas";

const organizationFields = ["name", "slug"] as const;

function OrganizationForm({ organization }: { organization: Organization }) {
  const queryClient = useQueryClient();
  const router = useRouter();
  const { notify } = useSnackbar();
  const [formError, setFormError] = useState<string | null>(null);
  const {
    control,
    handleSubmit,
    setError,
    formState: { isSubmitting, isDirty },
  } = useForm<OrganizationUpdateValues>({
    resolver: zodResolver(organizationUpdateSchema),
    defaultValues: { name: organization.name, slug: organization.slug },
  });

  const submit = async (values: OrganizationUpdateValues) => {
    setFormError(null);
    try {
      await getBrowserApi().organizations.updateCurrent(values);
      notify("Organisasi diperbarui.", "success");
      await queryClient.invalidateQueries({ queryKey: queryKeys.organization.current() });
      router.refresh();
    } catch (error) {
      const apiError = normalizeApiError(error);
      let mapped = false;
      for (const fieldError of apiError.fieldErrors) {
        const field = organizationFields.find((name) => name === fieldError.field);
        if (field) {
          setError(field, { type: "server", message: fieldError.message });
          mapped = true;
        }
      }
      if (!mapped) setFormError(apiError.message);
    }
  };

  return (
    <Paper component="section" aria-label="Pengaturan organisasi" sx={{ p: 2.5, maxWidth: 720 }}>
      <Box sx={{ display: "flex", alignItems: "center", gap: 1.5, mb: 2 }}>
        <Typography variant="h3" component="h3">
          Organisasi
        </Typography>
        <StatusDot
          tone={organization.status === "active" ? "success" : "neutral"}
          label={organization.status}
        />
      </Box>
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
          <FormTextField
            control={control}
            name="name"
            label="Nama organisasi"
            fullWidth
            disabled={isSubmitting}
          />
          <FormTextField
            control={control}
            name="slug"
            label="Slug organisasi"
            fullWidth
            disabled={isSubmitting}
          />
          <Box>
            <Button
              type="submit"
              variant="contained"
              size="small"
              loading={isSubmitting}
              disabled={isSubmitting || !isDirty}
            >
              Simpan organisasi
            </Button>
          </Box>
        </Stack>
      </Box>
    </Paper>
  );
}

export function SettingsOrganizationSection() {
  const queries = getBrowserQueries();
  const organizationQuery = useQuery(queries.organization());

  if (organizationQuery.isPending) {
    return (
      <Paper sx={{ p: 2.5, maxWidth: 720 }}>
        <Skeleton variant="text" width="30%" height={30} />
        <Skeleton variant="rounded" height={40} sx={{ mt: 2 }} />
        <Skeleton variant="rounded" height={40} sx={{ mt: 1.5 }} />
        <Skeleton variant="rounded" width={150} height={36} sx={{ mt: 2 }} />
      </Paper>
    );
  }
  if (organizationQuery.isError) {
    return <QueryErrorNotice message="Organisasi tidak dapat dimuat." onRetry={() => { void organizationQuery.refetch(); }} />;
  }
  return <OrganizationForm organization={organizationQuery.data} />;
}
