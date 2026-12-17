import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";

import { LinkButton } from "@/components/navigation/link-button";

export default function NotFound() {
  return (
    <Box
      component="main"
      sx={{
        minHeight: "100dvh",
        display: "grid",
        placeItems: "center",
        px: 2,
      }}
    >
      <Box sx={{ maxWidth: 420 }}>
        <Typography variant="h2" component="h1">
          Halaman tidak ditemukan
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 1, mb: 2.5 }}>
          Alamat yang Anda buka tidak tersedia atau sudah dipindahkan.
        </Typography>
        <LinkButton href="/dashboard" variant="contained">
          Kembali ke dashboard
        </LinkButton>
      </Box>
    </Box>
  );
}
