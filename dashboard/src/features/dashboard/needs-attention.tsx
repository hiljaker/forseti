"use client";

import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import Link from "next/link";

import type { ExceptionAgingReport } from "@/api/client";
import { MiniBarChart } from "@/components/data/mini-bar-chart";
import { ToneDot } from "@/components/data/status-dot";
import { palette } from "@/theme/tokens";

import type { AttentionItem } from "./attention";

const bucketColors: Record<string, string> = {
  "0-1d": palette.info,
  "1-3d": palette.inkMuted,
  "3-7d": palette.warning,
  ">7d": palette.danger,
};

export function NeedsAttentionPanel({
  items,
  aging,
}: {
  items: AttentionItem[];
  aging?: ExceptionAgingReport | undefined;
}) {
  return (
    <Paper component="section" aria-label="Perlu perhatian" sx={{ p: { xs: 2.25, md: 2.75 }, height: "100%" }}>
      <Typography variant="h3" component="h2">
        Perlu perhatian
      </Typography>

      {items.length === 0 ? (
        <Box sx={{ mt: 2, display: "flex", alignItems: "center", gap: 1 }}>
          <ToneDot tone="success" />
          <Typography variant="body2" color="text.secondary">
            Tidak ada yang perlu perhatian saat ini.
          </Typography>
        </Box>
      ) : (
        <Stack spacing={0} sx={{ mt: 1.25 }}>
          {items.map((item, index) => (
            <Box
              key={item.id}
              sx={{
                py: 1.5,
                borderBottom: index === items.length - 1 ? 0 : "1px solid",
                borderColor: "divider",
                display: "flex",
                flexDirection: { xs: "column", sm: "row" },
                alignItems: { xs: "flex-start", sm: "flex-start" },
                justifyContent: "space-between",
                gap: { xs: 0.75, sm: 2 },
              }}
            >
              <Box sx={{ minWidth: 0 }}>
                <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                  <ToneDot tone={item.tone} />
                  <Typography sx={{ fontSize: "0.875rem", fontWeight: 600 }}>
                    {item.title}
                  </Typography>
                </Box>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, pl: 1.9 }}>
                  {item.detail}
                </Typography>
              </Box>
              <Link
                href={item.href}
                className="link-accent"
                style={{ fontSize: "0.875rem", whiteSpace: "nowrap" }}
              >
                {item.actionLabel}
              </Link>
            </Box>
          ))}
        </Stack>
      )}

      {aging && aging.total > 0 ? (
        <Box sx={{ mt: 2, pt: 2, borderTop: "1px solid", borderColor: "divider" }}>
          <MiniBarChart
            title="Aging exception terbuka"
            items={aging.buckets.map((bucket) => ({
              label: bucket.bucket,
              value: bucket.count,
              color: bucketColors[bucket.bucket] ?? palette.info,
            }))}
          />
        </Box>
      ) : null}
    </Paper>
  );
}
