"use client";

import Box from "@mui/material/Box";
import Button from "@mui/material/Button";

export function FilterActions({
  onReset,
  isResetDisabled = false,
}: {
  onReset: () => void;
  isResetDisabled?: boolean;
}) {
  return (
    <Box
      sx={{
        display: "flex",
        gap: 1,
        alignItems: "center",
        flexWrap: "wrap",
        minHeight: 40,
      }}
    >
      <Button
        type="submit"
        variant="contained"
        size="small"
        sx={{ flex: { xs: "1 1 auto", sm: "0 0 auto" } }}
      >
        Terapkan
      </Button>
      <Button
        type="button"
        variant="text"
        size="small"
        onClick={onReset}
        disabled={isResetDisabled}
        sx={{ flex: { xs: "1 1 auto", sm: "0 0 auto" } }}
      >
        Reset
      </Button>
    </Box>
  );
}
