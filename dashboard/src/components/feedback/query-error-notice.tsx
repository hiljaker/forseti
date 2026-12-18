"use client";

import ErrorOutlineIcon from "@mui/icons-material/ErrorOutline";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";

import { palette } from "@/theme/tokens";

export function QueryErrorNotice({
  message,
  onRetry,
}: {
  message: string;
  onRetry?: () => void;
}) {
  return (
    <Paper
      role="alert"
      sx={{
        display: "flex",
        alignItems: "center",
        gap: 1.5,
        flexWrap: "wrap",
        px: 2,
        py: 1.75,
        backgroundColor: palette.dangerSoft,
        borderColor: palette.danger,
      }}
    >
      <ErrorOutlineIcon sx={{ color: palette.danger, fontSize: 20 }} aria-hidden="true" />
      <Typography
        variant="body2"
        sx={{ flex: "1 1 220px", minWidth: 0, color: palette.ink }}
      >
        {message}
      </Typography>
      {onRetry ? (
        <Box sx={{ ml: "auto" }}>
          <Button variant="outlined" size="small" onClick={onRetry}>
            Coba lagi
          </Button>
        </Box>
      ) : null}
    </Paper>
  );
}
