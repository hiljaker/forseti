import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";

import { LinkButton } from "@/components/navigation/link-button";

export const metadata: Metadata = {
  title: "Halaman tidak ditemukan",
};

export default function NotFound() {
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
      <Box sx={{ width: "100%", maxWidth: 460 }}>
        <Typography
          component="p"
          sx={{ mb: 3, fontSize: "1.0625rem", fontWeight: 700, letterSpacing: "-0.03em" }}
        >
          FORSETI
        </Typography>
        <Paper sx={{ p: { xs: 3, sm: 4 } }}>
          <Typography variant="h2" component="h1" sx={{ fontSize: "1.5rem" }}>
            Halaman tidak ditemukan
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1, mb: 3, maxWidth: "42ch" }}>
            Alamat yang Anda buka tidak tersedia atau sudah dipindahkan.
          </Typography>
          <LinkButton href="/dashboard" variant="contained">
            Kembali ke dashboard
          </LinkButton>
        </Paper>
      </Box>
    </Box>
  );
}
