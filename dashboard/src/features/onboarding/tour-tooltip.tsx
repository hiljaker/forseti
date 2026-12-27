"use client";

import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import { useId } from "react";
import type { TooltipRenderProps } from "react-joyride";

export function TourTooltip({
  index,
  size,
  step,
  isLastStep,
  backProps,
  primaryProps,
  skipProps,
  tooltipProps,
}: TooltipRenderProps) {
  const titleId = useId();
  const bodyId = useId();

  return (
    <Paper
      {...tooltipProps}
      aria-labelledby={step.title ? titleId : undefined}
      aria-describedby={bodyId}
      sx={{
        maxWidth: 400,
        p: 2.5,
        borderColor: "lineStrong",
        outline: "none",
      }}
    >
      <Typography variant="caption" color="text.secondary" className="mono">
        Langkah {index + 1} dari {size}
      </Typography>
      {step.title ? (
        <Typography
          id={titleId}
          component="h2"
          sx={{
            mt: 0.5,
            fontSize: "1.25rem",
            fontWeight: 600,
            letterSpacing: "-0.02em",
          }}
        >
          {step.title}
        </Typography>
      ) : null}
      <Typography
        id={bodyId}
        component="div"
        variant="body2"
        color="text.secondary"
        sx={{ mt: 1, lineHeight: 1.6 }}
      >
        {step.content}
      </Typography>
      <Stack
        direction="row"
        spacing={1.5}
        sx={{ mt: 2.5, alignItems: "center", justifyContent: "space-between" }}
      >
        <Button
          variant="text"
          size="small"
          onClick={skipProps.onClick}
          aria-label={skipProps["aria-label"]}
          sx={{ px: 1 }}
        >
          Lewati
        </Button>
        <Stack direction="row" spacing={1}>
          {index > 0 ? (
            <Button
              variant="outlined"
              size="small"
              onClick={backProps.onClick}
              aria-label={backProps["aria-label"]}
            >
              Kembali
            </Button>
          ) : null}
          <Button
            variant="contained"
            size="small"
            onClick={primaryProps.onClick}
            aria-label={primaryProps["aria-label"]}
          >
            {isLastStep ? "Selesai" : "Lanjut"}
          </Button>
        </Stack>
      </Stack>
    </Paper>
  );
}
