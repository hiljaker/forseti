"use client";

import Box from "@mui/material/Box";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";

import { fontFamilies } from "@/theme/tokens";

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
}: {
  title: string;
  items: MiniBarItem[];
  valueFormatter?: (value: number) => string;
}) {
  const maxValue = Math.max(1, ...items.map((item) => item.value));
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ fontWeight: 600 }}>
        {title}
      </Typography>
      <Stack spacing={0.75} sx={{ mt: 1 }}>
        {items.map((item, index) => {
          const widthPercent = item.value === 0 ? 0 : Math.max(4, (item.value / maxValue) * 100);
          return (
            <Box
              key={item.id ?? `${item.label}-${index}`}
              sx={{
                display: "grid",
                gridTemplateColumns: "72px minmax(0, 1fr) 36px",
                alignItems: "center",
                gap: 1,
              }}
            >
              <Typography variant="caption" color="text.secondary" noWrap>
                {item.label}
              </Typography>
              <Box
                role="img"
                aria-label={`${item.label}: ${valueFormatter ? valueFormatter(item.value) : item.value}`}
                sx={{
                  height: 7,
                  borderRadius: 1,
                  backgroundColor: "background.default",
                  border: "1px solid",
                  borderColor: "divider",
                  overflow: "hidden",
                }}
              >
                <Box
                  sx={{
                    width: `${widthPercent}%`,
                    height: "100%",
                    backgroundColor: item.color ?? "primary.main",
                    transition: "width 160ms cubic-bezier(0.2, 0, 0, 1)",
                  }}
                />
              </Box>
              <Typography
                sx={{
                  fontFamily: fontFamilies.mono,
                  fontSize: "0.72rem",
                  textAlign: "right",
                  fontVariantNumeric: "tabular-nums",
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
