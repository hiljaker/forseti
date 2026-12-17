"use client";

import Alert from "@mui/material/Alert";
import Snackbar from "@mui/material/Snackbar";
import type { AlertColor } from "@mui/material";
import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from "react";

type SnackbarMessage = {
  message: string;
  severity: AlertColor;
  key: number;
};

type SnackbarContextValue = {
  notify: (message: string, severity?: AlertColor) => void;
};

const SnackbarContext = createContext<SnackbarContextValue | null>(null);

export function SnackbarProvider({ children }: { children: ReactNode }) {
  const [current, setCurrent] = useState<SnackbarMessage | null>(null);

  const notify = useCallback((message: string, severity: AlertColor = "info") => {
    setCurrent({ message, severity, key: Date.now() });
  }, []);

  const value = useMemo(() => ({ notify }), [notify]);

  return (
    <SnackbarContext.Provider value={value}>
      {children}
      <Snackbar
        key={current?.key}
        open={current !== null}
        autoHideDuration={5000}
        anchorOrigin={{ vertical: "bottom", horizontal: "right" }}
        onClose={() => setCurrent(null)}
      >
        {current ? (
          <Alert
            onClose={() => setCurrent(null)}
            severity={current.severity}
            variant="outlined"
            sx={{ backgroundColor: "background.paper", minWidth: 280 }}
          >
            {current.message}
          </Alert>
        ) : undefined}
      </Snackbar>
    </SnackbarContext.Provider>
  );
}

export function useSnackbar(): SnackbarContextValue {
  const context = useContext(SnackbarContext);
  if (!context) {
    throw new Error("useSnackbar harus dipakai di dalam SnackbarProvider");
  }
  return context;
}
