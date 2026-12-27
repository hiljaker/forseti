import Box from "@mui/material/Box";

/**
 * Three converging bars: payment, settlement, and bank stacked toward one
 * source of truth. Used as the FORSETTI mark across login and the app shell.
 */
export function BrandMark({ size = 22 }: { size?: number }) {
  return (
    <Box
      component="svg"
      aria-hidden="true"
      focusable="false"
      viewBox="0 0 28 24"
      width={size}
      height={Math.round(size * (24 / 28))}
      sx={{ display: "block", flexShrink: 0, color: "inherit" }}
    >
      <rect x="0" y="2" width="28" height="5" fill="currentColor" />
      <rect x="5" y="9.5" width="23" height="5" fill="currentColor" />
      <rect x="10" y="17" width="18" height="5" fill="currentColor" />
    </Box>
  );
}

export function BrandLockup({ size = 22 }: { size?: number }) {
  return (
    <Box
      component="span"
      sx={{
        display: "inline-flex",
        alignItems: "center",
        gap: 1,
        color: "inherit",
        lineHeight: 1,
      }}
    >
      <BrandMark size={size} />
      <Box
        component="span"
        sx={{
          fontSize: "1.25rem",
          fontWeight: 700,
          letterSpacing: "-0.045em",
          lineHeight: 1,
        }}
      >
        FORSETTI
      </Box>
    </Box>
  );
}
