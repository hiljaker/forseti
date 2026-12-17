import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { LoginForm } from "@/features/auth/login-form";
import { safeRedirectPath } from "@/lib/auth/redirect";
import { getSession } from "@/lib/auth/session";
import { fontFamilies, ledgerPalette } from "@/theme/tokens";

export const metadata: Metadata = {
  title: "Masuk — FORSETI",
};

type LoginPageProps = {
  searchParams: Promise<{ next?: string }>;
};

const layers = [
  { name: "Payment", note: "Expected payment dan transaksi provider" },
  { name: "Settlement", note: "Fee, pajak, reserve, dan payout" },
  { name: "Bank", note: "Mutasi bank dan pencocokan payout" },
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
        display: "grid",
        gridTemplateColumns: { xs: "1fr", md: "minmax(320px, 0.9fr) minmax(420px, 1.1fr)" },
        backgroundColor: "background.default",
      }}
    >
      <Box
        sx={{
          display: { xs: "none", md: "flex" },
          flexDirection: "column",
          justifyContent: "space-between",
          px: { md: 6, lg: 8 },
          py: 6,
          backgroundColor: ledgerPalette.greenDark,
          color: ledgerPalette.paperRaised,
          borderRight: "1px solid",
          borderColor: "divider",
        }}
      >
        <Box>
          <Typography
            component="p"
            sx={{
              fontFamily: fontFamilies.mono,
              fontSize: "0.875rem",
              letterSpacing: "0.12em",
              fontWeight: 600,
            }}
          >
            FORSETI
          </Typography>
          <Typography
            component="h1"
            sx={{
              mt: 7,
              fontSize: "2rem",
              lineHeight: 1.2,
              fontWeight: 600,
              letterSpacing: "-0.02em",
              maxWidth: "16ch",
            }}
          >
            Rekonsiliasi tiga lapis, tanpa menebak.
          </Typography>
          <Typography
            sx={{
              mt: 2,
              maxWidth: "44ch",
              color: "rgba(255, 252, 246, 0.78)",
              lineHeight: 1.6,
            }}
          >
            Catatan payment, settlement, dan bank dicocokkan dengan bukti yang bisa
            ditelusuri, dari ingestion sampai periode ditutup.
          </Typography>
        </Box>

        <Stack spacing={0} sx={{ borderTop: "1px solid rgba(255, 252, 246, 0.24)" }}>
          {layers.map((layer) => (
            <Box
              key={layer.name}
              sx={{
                display: "flex",
                alignItems: "baseline",
                gap: 2,
                py: 1.75,
                borderBottom: "1px solid rgba(255, 252, 246, 0.16)",
              }}
            >
              <Typography
                component="span"
                sx={{
                  fontFamily: fontFamilies.mono,
                  fontSize: "0.75rem",
                  color: "rgba(255, 252, 246, 0.6)",
                  minWidth: 26,
                }}
              >
                {String(layers.indexOf(layer) + 1).padStart(2, "0")}
              </Typography>
              <Box>
                <Typography component="span" sx={{ fontWeight: 600, fontSize: "0.875rem" }}>
                  {layer.name}
                </Typography>
                <Typography
                  component="span"
                  sx={{
                    display: "block",
                    mt: 0.25,
                    fontSize: "0.78rem",
                    color: "rgba(255, 252, 246, 0.64)",
                  }}
                >
                  {layer.note}
                </Typography>
              </Box>
            </Box>
          ))}
        </Stack>
      </Box>

      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          px: { xs: 2, sm: 4 },
          py: { xs: 4, md: 8 },
        }}
      >
        <Paper
          sx={{
            width: "100%",
            maxWidth: 420,
            p: { xs: 3, sm: 4 },
            backgroundColor: "background.paper",
          }}
        >
          <Stack spacing={0.75} sx={{ mb: 3 }}>
            <Typography
              component="p"
              sx={{
                display: { xs: "block", md: "none" },
                fontFamily: fontFamilies.mono,
                fontSize: "0.75rem",
                letterSpacing: "0.12em",
                fontWeight: 600,
                color: "primary.main",
              }}
            >
              FORSETI
            </Typography>
            <Typography variant="h2" component="h1">
              Masuk ke workspace
            </Typography>
            <Typography variant="body2" color="text.secondary">
              Gunakan organisasi, email, dan password yang diberikan admin Anda.
            </Typography>
          </Stack>
          <LoginForm redirectTo={redirectTo} />
        </Paper>
      </Box>
    </Box>
  );
}
