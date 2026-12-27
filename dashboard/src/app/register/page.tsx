import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { BrandLockup } from "@/components/layout/brand-mark";
import { RegisterForm } from "@/features/auth/register-form";
import { getSession } from "@/lib/auth/session";
import { palette } from "@/theme/tokens";

export const metadata: Metadata = {
  title: "Daftar",
};

export default async function RegisterPage() {
  const session = await getSession();
  if (session) {
    redirect("/dashboard");
  }

  return (
    <Box component="main" sx={{ minHeight: "100dvh", backgroundColor: "background.default" }}>
      <Box
        className="on-dark"
        sx={{
          px: { xs: 2.5, md: 4 },
          pt: { xs: 3, md: 4 },
          pb: { xs: 12, md: 16 },
          backgroundColor: palette.ink,
          color: palette.onDark,
        }}
      >
        <Box sx={{ maxWidth: 1120, mx: "auto" }}>
          <BrandLockup size={24} />
          <Typography
            component="h1"
            sx={{
              mt: { xs: 6, md: 9 },
              maxWidth: "16ch",
              fontSize: { xs: "2.5rem", sm: "3.25rem", md: "3.5rem" },
              fontWeight: 600,
              lineHeight: 0.98,
              letterSpacing: "-0.045em",
              textWrap: "balance",
            }}
          >
            Mulai dari workspace sendiri.
          </Typography>
          <Typography
            sx={{
              mt: { xs: 2, md: 2.5 },
              maxWidth: "56ch",
              fontSize: { xs: "1rem", md: "1.125rem" },
              lineHeight: 1.6,
              color: palette.onDarkMuted,
            }}
          >
            Buat workspace baru sebagai Admin, atau kirim permintaan bergabung ke
            organisasi yang sudah ada. Tidak perlu verifikasi email.
          </Typography>
        </Box>
      </Box>

      <Box
        sx={{
          maxWidth: 1120,
          mx: "auto",
          px: { xs: 2.5, md: 4 },
          pb: { xs: 5, md: 8 },
          display: "grid",
          gridTemplateColumns: { xs: "1fr", md: "minmax(0, 1fr) minmax(380px, 480px)" },
          columnGap: { md: 8, lg: 12 },
          alignItems: "start",
        }}
      >
        <Stack spacing={2} sx={{ order: { xs: 2, md: 1 }, pt: { xs: 4, md: 1 } }}>
          <Typography
            component="h2"
            sx={{ fontSize: "0.875rem", fontWeight: 600, color: "text.secondary" }}
          >
            Dua cara masuk
          </Typography>
          <Stack sx={{ borderTop: "1px solid", borderColor: "divider" }}>
            <Box sx={{ py: 1.75, borderBottom: "1px solid", borderColor: "divider" }}>
              <Typography sx={{ fontSize: "1.0625rem", fontWeight: 600 }}>
                Buat workspace
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                Anda menjadi Admin organisasi. Opsional: isi langsung dengan data contoh
                sintetis agar dashboard, exception, dan laporan bisa ditelusuri.
              </Typography>
            </Box>
            <Box sx={{ py: 1.75, borderBottom: "1px solid", borderColor: "divider" }}>
              <Typography sx={{ fontSize: "1.0625rem", fontWeight: 600 }}>
                Gabung organisasi
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                Masukkan slug organisasi dari Admin. Permintaan menunggu persetujuan;
                Admin memilih role Analyst, Supervisor, atau Admin untuk Anda.
              </Typography>
            </Box>
          </Stack>
        </Stack>

        <Paper
          sx={{
            order: { xs: 1, md: 2 },
            mt: { xs: -9, md: -12 },
            p: { xs: 3, sm: 4 },
            position: "relative",
            zIndex: 1,
            backgroundColor: "background.paper",
            borderColor: "lineStrong",
          }}
        >
          <Stack spacing={1} sx={{ mb: 2.5 }}>
            <Typography
              variant="h2"
              component="h2"
              sx={{ fontSize: "1.75rem", letterSpacing: "-0.025em" }}
            >
              Daftar
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ maxWidth: "42ch" }}>
              Pilih membuat workspace baru atau meminta bergabung ke organisasi yang
              sudah ada.
            </Typography>
          </Stack>
          <RegisterForm />
        </Paper>
      </Box>
    </Box>
  );
}
