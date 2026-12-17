"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useEffect } from "react";

import { LinkButton } from "@/components/navigation/link-button";

export default function AppError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);

  return (
    <Box
      component="main"
      sx={{
        minHeight: "100dvh",
        display: "grid",
        placeItems: "center",
        px: 2,
        backgroundColor: "background.default",
      }}
    >
      <Paper sx={{ p: 3, maxWidth: 480 }}>
        <Typography variant="h2" component="h1">
          Halaman tidak dapat dimuat
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
          API atau sesi mungkin sedang bermasalah. Coba muat ulang halaman; bila masih
          gagal, periksa koneksi ke server FORSETI.
        </Typography>
        <Stack direction="row" spacing={1} sx={{ mt: 2.5 }}>
          <Button variant="contained" size="small" onClick={reset}>
            Coba lagi
          </Button>
          <LinkButton href="/dashboard" variant="outlined" size="small">
            Kembali ke dashboard
          </LinkButton>
        </Stack>
      </Paper>
    </Box>
  );
}
