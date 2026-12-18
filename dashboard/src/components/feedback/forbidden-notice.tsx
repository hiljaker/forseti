"use client";

import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";

import { LinkButton } from "@/components/navigation/link-button";

export function ForbiddenNotice({ title, message }: { title: string; message: string }) {
  return (
    <Stack spacing={2.5}>
      <Typography variant="h2" component="h2">
        {title}
      </Typography>
      <Paper sx={{ p: { xs: 2.5, sm: 3 }, maxWidth: 620 }}>
        <Typography variant="body2" color="text.secondary">
          {message}
        </Typography>
        <Stack direction="row" spacing={1} sx={{ mt: 2.5 }}>
          <LinkButton href="/dashboard" variant="contained" size="small">
            Kembali ke dashboard
          </LinkButton>
        </Stack>
      </Paper>
    </Stack>
  );
}
