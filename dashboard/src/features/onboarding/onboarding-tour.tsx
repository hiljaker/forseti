"use client";

import Box from "@mui/material/Box";
import { useTheme } from "@mui/material/styles";
import useMediaQuery from "@mui/material/useMediaQuery";
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { Joyride, type EventData, type Options } from "react-joyride";

import { palette } from "@/theme/tokens";

import { buildTourSteps } from "./tour-steps";
import { TourTooltip } from "./tour-tooltip";

const visuallyHidden = {
  position: "absolute",
  width: 1,
  height: 1,
  overflow: "hidden",
  clip: "rect(0 0 0 0)",
  whiteSpace: "nowrap",
} as const;

const tourOptions: Partial<Options> = {
  zIndex: 1600,
  primaryColor: palette.accent,
  textColor: palette.ink,
  backgroundColor: palette.surface1,
  overlayColor: "rgba(18, 21, 18, 0.55)",
  spotlightRadius: 4,
  targetWaitTimeout: 3000,
  skipBeacon: true,
  showProgress: false,
};

const tourLocale = {
  back: "Kembali",
  next: "Lanjut",
  last: "Selesai",
  skip: "Lewati",
  close: "Tutup",
};

function subscribeNoop(): () => void {
  return () => {};
}

// false saat SSR/hydration, true setelah mounted di client.
function useHydrated(): boolean {
  return useSyncExternalStore(
    subscribeNoop,
    () => true,
    () => false,
  );
}

type OnboardingTourProps = {
  active: boolean;
  roles: readonly string[];
  onRunningChange: (running: boolean) => void;
  onFinished: () => void;
};

export function OnboardingTour({
  active,
  roles,
  onRunningChange,
  onFinished,
}: OnboardingTourProps) {
  const theme = useTheme();
  const isDesktop = useMediaQuery(theme.breakpoints.up("lg"), { noSsr: true });
  const isHydrated = useHydrated();
  const [currentIndex, setCurrentIndex] = useState(0);
  const finishedRef = useRef(false);

  const steps = useMemo(
    () => buildTourSteps({ roles, isDesktop }),
    [roles, isDesktop],
  );
  const run = active && isHydrated;

  useEffect(() => {
    onRunningChange(run);
    return () => onRunningChange(false);
  }, [run, onRunningChange]);

  const handleEvent = useCallback(
    (data: EventData) => {
      if (data.type === "tooltip") {
        setCurrentIndex(data.index);
      }
      if (data.type === "tour:end" && !finishedRef.current) {
        finishedRef.current = true;
        onFinished();
      }
    },
    [onFinished],
  );

  const activeStep = steps[currentIndex];
  const activeTitle =
    activeStep && typeof activeStep.title === "string" ? activeStep.title : "";
  const announcement = run
    ? `Panduan langkah ${currentIndex + 1} dari ${steps.length}: ${activeTitle}`
    : "";

  return (
    <>
      <Box component="span" aria-live="polite" sx={visuallyHidden}>
        {announcement}
      </Box>
      <Joyride
        run={run}
        steps={steps}
        continuous
        scrollToFirstStep
        tooltipComponent={TourTooltip}
        options={tourOptions}
        locale={tourLocale}
        onEvent={handleEvent}
      />
    </>
  );
}
