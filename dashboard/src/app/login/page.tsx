import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";
import NextLink from "next/link";
import { redirect } from "next/navigation";

import { BrandLockup } from "@/components/layout/brand-mark";
import { LoginForm } from "@/features/auth/login-form";
import { safeRedirectPath } from "@/lib/auth/redirect";
import { getSession } from "@/lib/auth/session";
import { palette } from "@/theme/tokens";

export const metadata: Metadata = {
  title: "Masuk",
};

type LoginPageProps = {
  searchParams: Promise<{ next?: string }>;
};

const authMaxWidth = 1200;

const layers = [
  { name: "Payment", note: "Expected payment dan transaksi provider." },
  { name: "Settlement", note: "Fee, pajak, reserve, dan payout." },
  { name: "Bank", note: "Mutasi bank dan pencocokan payout." },
] as const;

export default async function LoginPage({ searchParams }: LoginPageProps) {
  const session = await getSession();
  if (session) {
    redirect("/dashboard");
  }
  const params = await searchParams;
  const redirectTo = safeRedirectPath(params.next);

  return (
    <Box
      component="main"
      sx={{
        minHeight: "100dvh",
        backgroundColor: "background.default",
      }}
    >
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
        <Box sx={{ maxWidth: authMaxWidth, mx: "auto" }}>
          <BrandLockup size={24} />
          <Typography
            component="h1"
            sx={{
              mt: { xs: 6, md: 9 },
              maxWidth: "14ch",
              fontSize: { xs: "2.5rem", sm: "3.25rem", md: "3.5rem", lg: "4rem" },
              fontWeight: 600,
              lineHeight: 0.98,
              letterSpacing: "-0.045em",
              textWrap: "balance",
            }}
          >
            Setiap angka punya sumber.
          </Typography>
          <Typography
            sx={{
              mt: { xs: 2, md: 2.5 },
              maxWidth: "52ch",
              fontSize: { xs: "1rem", md: "1.125rem" },
              lineHeight: 1.6,
              color: palette.onDarkMuted,
            }}
          >
            Cocokkan payment, settlement, dan mutasi bank. Telusuri selisih sampai
            buktinya, lalu putuskan resolusi dan tutup periode.
          </Typography>
        </Box>
      </Box>

      <Box
        sx={{
          maxWidth: authMaxWidth,
          mx: "auto",
          px: { xs: 2.5, md: 4 },
          pb: { xs: 5, md: 8 },
          display: "grid",
          gridTemplateColumns: { xs: "1fr", md: "minmax(0, 1fr) minmax(360px, 440px)" },
          columnGap: { md: 8, lg: 12 },
          alignItems: "start",
        }}
      >
        <Box sx={{ order: { xs: 2, md: 1 }, pt: { xs: 4, md: 1 } }}>
          <Typography
            component="h2"
            sx={{ fontSize: "0.875rem", fontWeight: 600, color: "text.secondary" }}
          >
            Tiga lapis yang dicocokkan
          </Typography>
          <Stack sx={{ mt: 1.5, borderTop: "1px solid", borderColor: "divider" }}>
            {layers.map((layer) => (
              <Box
                key={layer.name}
                sx={{
                  py: 1.75,
                  display: "flex",
                  alignItems: "baseline",
                  justifyContent: "space-between",
                  gap: 3,
                  borderBottom: "1px solid",
                  borderColor: "divider",
                }}
              >
                <Typography sx={{ fontSize: "1.0625rem", fontWeight: 600, flexShrink: 0 }}>
                  {layer.name}
                </Typography>
                <Typography
                  variant="body2"
                  color="text.secondary"
                  sx={{ textAlign: "right", maxWidth: "36ch" }}
                >
                  {layer.note}
                </Typography>
              </Box>
            ))}
          </Stack>
        </Box>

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
          <Stack spacing={1} sx={{ mb: 3.5 }}>
            <Typography variant="h2" component="h2" sx={{ fontSize: "1.75rem", letterSpacing: "-0.025em" }}>
              Masuk ke workspace
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ maxWidth: "42ch" }}>
              Gunakan slug organisasi, email, dan password yang diberikan admin Anda.
            </Typography>
          </Stack>
          <LoginForm redirectTo={redirectTo} />
          <Typography variant="body2" color="text.secondary" sx={{ mt: 2.5 }}>
            Belum punya akun?{" "}
            <NextLink href="/register" className="link-accent">
              Daftar atau gabung organisasi
            </NextLink>
          </Typography>
        </Paper>
      </Box>
    </Box>
  );
}
