import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { LoginForm } from "@/features/auth/login-form";
import { safeRedirectPath } from "@/lib/auth/redirect";
import { getSession } from "@/lib/auth/session";
import { TieMark } from "@/components/data/status-dot";
import { palette } from "@/theme/tokens";

export const metadata: Metadata = {
  title: "Masuk",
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
        gridTemplateColumns: { xs: "1fr", md: "minmax(360px, 0.92fr) minmax(440px, 1.08fr)" },
        backgroundColor: "background.default",
      }}
    >
      <Box
        className="on-dark"
        sx={{
          display: { xs: "none", md: "flex" },
          flexDirection: "column",
          justifyContent: "space-between",
          px: { md: 6, lg: 8 },
          py: 6,
          backgroundColor: palette.ink,
          color: palette.onDark,
        }}
      >
        <Box>
          <Typography
            component="p"
            sx={{
              fontSize: "1.0625rem",
              letterSpacing: "-0.03em",
              fontWeight: 700,
              lineHeight: 1.15,
            }}
          >
            FORSETI
          </Typography>
          <Typography
            component="h1"
            sx={{
              mt: { md: 8, lg: 10 },
              fontSize: { md: "2.25rem", lg: "2.75rem" },
              lineHeight: 1.05,
              fontWeight: 600,
              letterSpacing: "-0.04em",
              maxWidth: "14ch",
            }}
          >
            Rekonsiliasi tiga lapis, tanpa menebak.
          </Typography>
          <Typography
            sx={{
              mt: 2.5,
              maxWidth: "42ch",
              color: palette.onDarkMuted,
              fontSize: "0.875rem",
              lineHeight: 1.65,
            }}
          >
            Catatan payment, settlement, dan bank dicocokkan dengan bukti yang bisa
            ditelusuri, dari ingestion sampai periode ditutup.
          </Typography>
        </Box>

        <Stack
          spacing={0}
          sx={{ borderTop: `1px solid ${palette.darkLine}`, maxWidth: 460 }}
        >
          {layers.map((layer) => (
            <Box
              key={layer.name}
              sx={{
                py: 1.75,
                borderBottom: `1px solid ${palette.darkLine}`,
                display: "flex",
                alignItems: "flex-start",
                gap: 1.5,
              }}
            >
              <Box sx={{ mt: 0.4, flexShrink: 0 }}>
                <TieMark />
              </Box>
              <Box>
                <Typography component="span" sx={{ fontWeight: 600, fontSize: "0.875rem" }}>
                  {layer.name}
                </Typography>
                <Typography
                  component="span"
                  sx={{
                    display: "block",
                    mt: 0.35,
                    fontSize: "0.78rem",
                    color: palette.onDarkMuted,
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
          <Stack spacing={1} sx={{ mb: 3.5 }}>
            <Typography
              component="p"
              sx={{
                display: { xs: "block", md: "none" },
                fontSize: "1.0625rem",
                letterSpacing: "-0.03em",
                fontWeight: 700,
                color: palette.ink,
              }}
            >
              FORSETI
            </Typography>
            <Typography variant="h2" component="h2" sx={{ fontSize: "1.5rem" }}>
              Masuk ke workspace
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ maxWidth: "42ch" }}>
              Gunakan slug organisasi, email, dan password yang diberikan admin Anda.
            </Typography>
          </Stack>
          <LoginForm redirectTo={redirectTo} />
        </Paper>
      </Box>
    </Box>
  );
}
