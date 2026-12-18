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
        py: 6,
        backgroundColor: "background.default",
      }}
    >
      <Box sx={{ width: "100%", maxWidth: 480 }}>
        <Typography
          component="p"
          sx={{ mb: 3, fontSize: "1.0625rem", fontWeight: 700, letterSpacing: "-0.03em" }}
        >
          FORSETI
        </Typography>
        <Paper sx={{ p: { xs: 3, sm: 4 } }}>
          <Typography variant="h2" component="h1" sx={{ fontSize: "1.5rem" }}>
            Halaman tidak dapat dimuat
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1, maxWidth: "44ch" }}>
            API atau sesi mungkin sedang bermasalah. Coba muat ulang halaman; bila masih
            gagal, periksa koneksi ke server FORSETI.
          </Typography>
          <Stack direction={{ xs: "column", sm: "row" }} spacing={1.25} sx={{ mt: 3 }}>
            <Button variant="contained" onClick={reset}>
              Coba lagi
            </Button>
            <LinkButton href="/dashboard" variant="outlined">
              Kembali ke dashboard
            </LinkButton>
          </Stack>
        </Paper>
      </Box>
    </Box>
  );
}
