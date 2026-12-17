import Box from "@mui/material/Box";
import Typography from "@mui/material/Typography";

import type { StatusTone } from "@/lib/domain/status";
import { ledgerPalette } from "@/theme/tokens";

const toneColors: Record<StatusTone, string> = {
  neutral: ledgerPalette.inkFaint,
  success: ledgerPalette.green,
  warning: ledgerPalette.ochre,
  danger: ledgerPalette.rust,
  info: ledgerPalette.slate,
};

export function ToneDot({ tone = "neutral" }: { tone?: StatusTone }) {
  return (
    <Box
      component="span"
      aria-hidden="true"
      sx={{
        display: "inline-block",
        width: 7,
        height: 7,
        borderRadius: "50%",
        backgroundColor: toneColors[tone],
        flexShrink: 0,
      }}
    />
  );
}

export function StatusDot({
  tone = "neutral",
  label,
}: {
  tone?: StatusTone;
  label: string;
}) {
  return (
    <Box
      component="span"
      sx={{ display: "inline-flex", alignItems: "center", gap: 0.75, whiteSpace: "nowrap" }}
    >
      <ToneDot tone={tone} />
      <Typography component="span" sx={{ fontSize: "0.76rem", fontWeight: 500 }}>
        {label}
      </Typography>
    </Box>
  );
}
