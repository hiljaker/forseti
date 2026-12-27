"use client";

import Box from "@mui/material/Box";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";

import { fontFamilies, palette } from "@/theme/tokens";

export type MiniBarItem = {
  id?: string;
  label: string;
  value: number;
  color?: string;
};

export function MiniBarChart({
  title,
  items,
  valueFormatter,
  dark = false,
}: {
  title: string;
  items: MiniBarItem[];
  valueFormatter?: (value: number) => string;
  dark?: boolean;
}) {
  const maxValue = Math.max(1, ...items.map((item) => item.value));
  const labelColor = dark ? palette.onDarkMuted : palette.inkMuted;
  const trackColor = dark ? palette.darkLine : palette.surface3;
  return (
    <Box>
      <Typography
        sx={{
          fontSize: "0.875rem",
          fontWeight: 600,
          color: labelColor,
        }}
      >
        {title}
      </Typography>
      <Stack spacing={0.85} sx={{ mt: 1.25 }}>
        {items.map((item, index) => {
          const widthPercent = item.value === 0 ? 0 : Math.max(4, (item.value / maxValue) * 100);
          return (
            <Box
              key={item.id ?? `${item.label}-${index}`}
              sx={{
                display: "grid",
                gridTemplateColumns: "124px minmax(0, 1fr) 48px",
                alignItems: "center",
                gap: 1.25,
              }}
            >
              <Typography
                sx={{
                  fontSize: "0.875rem",
                  lineHeight: 1.25,
                  color: labelColor,
                  whiteSpace: "normal",
                  overflowWrap: "anywhere",
                }}
              >
                {item.label}
              </Typography>
              <Box
                role="img"
                aria-label={`${item.label}: ${valueFormatter ? valueFormatter(item.value) : item.value}`}
                sx={{
                  height: 8,
                  borderRadius: 1,
                  backgroundColor: trackColor,
                  overflow: "hidden",
                }}
              >
                <Box
                  sx={{
                    width: `${widthPercent}%`,
                    height: "100%",
                    backgroundColor: item.color ?? palette.tieAccent,
                    transition: "width 220ms cubic-bezier(0.2, 0, 0, 1)",
                  }}
                />
              </Box>
              <Typography
                sx={{
                  fontFamily: fontFamilies.mono,
                  fontSize: "0.875rem",
                  textAlign: "right",
                  fontVariantNumeric: "tabular-nums",
                  color: dark ? palette.onDark : palette.ink,
                }}
              >
                {valueFormatter ? valueFormatter(item.value) : item.value}
              </Typography>
            </Box>
          );
        })}
      </Stack>
    </Box>
  );
}
