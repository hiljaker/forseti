"use client";

import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";

export function QueryErrorNotice({
  message,
  onRetry,
}: {
  message: string;
  onRetry?: () => void;
}) {
  return (
    <Alert
      severity="error"
      variant="outlined"
      role="alert"
      action={
        onRetry ? (
          <Button color="inherit" size="small" onClick={onRetry}>
            Coba lagi
          </Button>
        ) : undefined
      }
    >
      {message}
    </Alert>
  );
}
