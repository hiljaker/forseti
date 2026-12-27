import { createTheme } from "@mui/material/styles";

import { fontFamilies, motion, palette, radii } from "./tokens";

const focusRing = {
  outline: `2px solid ${palette.accent}`,
  outlineOffset: 2,
} as const;

const focusRingOnDark = {
  outline: `2px solid ${palette.onDark}`,
  outlineOffset: 2,
} as const;

export const theme = createTheme({
  cssVariables: true,
  palette: {
    mode: "light",
    primary: {
      main: palette.accent,
      dark: palette.accentHover,
      light: palette.accentSoft,
      contrastText: "#FFFFFF",
    },
    secondary: {
      main: palette.ink,
      dark: "#000000",
      light: palette.surface2,
      contrastText: palette.onDark,
    },
    background: {
      default: palette.surface0,
      paper: palette.surface1,
    },
    text: {
      primary: palette.ink,
      secondary: palette.inkMuted,
      disabled: palette.inkFaint,
    },
    divider: palette.line,
    error: { main: palette.danger, light: palette.dangerSoft },
    warning: { main: palette.warning, light: palette.warningSoft },
    success: { main: palette.tieDeep, light: palette.tieSoft },
    info: { main: palette.info, light: palette.surface2 },
  },
  typography: {
    fontFamily: fontFamilies.sans,
    fontSize: 16,
    h1: { fontSize: "3rem", fontWeight: 600, lineHeight: 1.02, letterSpacing: "-0.04em" },
    h2: { fontSize: "2.375rem", fontWeight: 600, lineHeight: 1.1, letterSpacing: "-0.03em" },
    h3: { fontSize: "1.375rem", fontWeight: 600, lineHeight: 1.25, letterSpacing: "-0.015em" },
    h4: { fontSize: "1.1875rem", fontWeight: 600, lineHeight: 1.3, letterSpacing: "-0.01em" },
    h5: { fontSize: "1.0625rem", fontWeight: 600, lineHeight: 1.35 },
    h6: { fontSize: "1rem", fontWeight: 600, lineHeight: 1.4 },
    subtitle1: { fontSize: "1.125rem", fontWeight: 600 },
    subtitle2: { fontSize: "1rem", fontWeight: 600 },
    body1: { fontSize: "1rem", lineHeight: 1.55 },
    body2: { fontSize: "0.9375rem", lineHeight: 1.5 },
    caption: { fontSize: "0.875rem", lineHeight: 1.4 },
    overline: {
      fontSize: "0.875rem",
      fontWeight: 600,
      letterSpacing: 0,
      textTransform: "none",
      lineHeight: 1.3,
    },
    button: { fontSize: "0.9375rem", fontWeight: 600, letterSpacing: 0, textTransform: "none" },
  },
  shape: {
    borderRadius: radii.control,
  },
  transitions: {
    duration: {
      shortest: 120,
      shorter: 140,
      short: 160,
      standard: 200,
    },
  },
  components: {
    MuiCssBaseline: {
      styleOverrides: {
        html: {
          colorScheme: "light",
          backgroundColor: palette.surface0,
        },
        body: {
          backgroundColor: palette.surface0,
          color: palette.ink,
          fontVariantNumeric: "tabular-nums",
          caretColor: palette.ink,
          WebkitFontSmoothing: "antialiased",
          MozOsxFontSmoothing: "grayscale",
        },
        "::selection": {
          backgroundColor: palette.accent,
          color: "#FFFFFF",
        },
        ":focus-visible": focusRing,
        ".on-dark :focus-visible": focusRingOnDark,
        ".on-dark .Mui-focusVisible": focusRingOnDark,
        a: {
          color: "inherit",
          textUnderlineOffset: "3px",
        },
        ".link-quiet": {
          color: "inherit",
          textDecoration: "none",
          "&:hover": { textDecoration: "underline", textUnderlineOffset: "3px" },
        },
        ".link-accent": {
          color: palette.accent,
          textDecoration: "underline",
          textDecorationColor: "rgba(29, 60, 201, 0.35)",
          textDecorationThickness: "1px",
          textUnderlineOffset: "3px",
          fontWeight: 600,
          "&:hover": {
            color: palette.accentHover,
            textDecorationColor: palette.accentHover,
          },
        },
        ".link-on-dark": {
          color: palette.onDark,
          textDecoration: "underline",
          textDecorationColor: "rgba(247, 245, 237, 0.35)",
          textUnderlineOffset: "3px",
          fontWeight: 600,
          "&:hover": { textDecorationColor: palette.onDark },
        },
        ".mono": {
          fontFamily: fontFamilies.mono,
          fontVariantNumeric: "tabular-nums",
        },
        ".numeric": {
          fontVariantNumeric: "tabular-nums",
        },
        "@media (max-width: 599.95px)": {
          "td .link-accent": {
            display: "inline-flex",
            alignItems: "center",
            minHeight: 44,
          },
        },
        "*": {
          scrollbarWidth: "thin",
          scrollbarColor: `${palette.lineStrong} transparent`,
        },
        "*::-webkit-scrollbar": {
          width: 10,
          height: 10,
        },
        "*::-webkit-scrollbar-thumb": {
          backgroundColor: palette.lineStrong,
          borderRadius: 2,
          border: `2px solid ${palette.surface0}`,
        },
        "*::-webkit-scrollbar-track": {
          backgroundColor: "transparent",
        },
        "@keyframes forsetti-claim-fill": {
          from: { transform: "scaleX(0)" },
          to: { transform: "scaleX(1)" },
        },
        "@keyframes forsetti-bar-grow": {
          from: { transform: "scaleX(0)" },
          to: { transform: "scaleX(1)" },
        },
        "@media (prefers-reduced-motion: reduce)": {
          "*, *::before, *::after": {
            animationDuration: "0.01ms !important",
            animationIterationCount: "1 !important",
            transitionDuration: "0.01ms !important",
            scrollBehavior: "auto !important",
          },
        },
      },
    },
    MuiPaper: {
      defaultProps: { elevation: 0 },
      styleOverrides: {
        root: {
          backgroundImage: "none",
          border: `1px solid ${palette.line}`,
          borderRadius: radii.panel,
          boxShadow: "none",
        },
      },
    },
    MuiAppBar: {
      defaultProps: { elevation: 0, color: "inherit" },
      styleOverrides: {
        root: {
          backgroundColor: palette.ink,
          color: palette.onDark,
          backgroundImage: "none",
          borderBottom: `1px solid ${palette.darkLine}`,
          boxShadow: "none",
        },
      },
    },
    MuiButton: {
      defaultProps: { disableElevation: true },
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          minHeight: 36,
          paddingInline: 16,
          fontWeight: 600,
          "&.Mui-focusVisible": focusRing,
          "&.MuiButton-sizeSmall": {
            minHeight: 34,
            paddingInline: 12,
            fontSize: "0.875rem",
          },
          "&.MuiButton-sizeLarge": {
            minHeight: 46,
            paddingInline: 20,
            fontSize: "1rem",
          },
          "@media (max-width: 599.95px)": {
            minHeight: 44,
            minWidth: 44,
            "&.MuiButton-sizeSmall": {
              minHeight: 44,
              minWidth: 44,
            },
          },
        },
        containedPrimary: {
          backgroundColor: palette.accent,
          color: "#FFFFFF",
          "&:hover": { backgroundColor: palette.accentHover },
          "&.Mui-disabled": {
            backgroundColor: palette.surface3,
            color: palette.inkMuted,
          },
        },
        outlined: {
          borderColor: palette.lineStrong,
          color: palette.ink,
          backgroundColor: palette.surface1,
          "&:hover": {
            borderColor: palette.ink,
            backgroundColor: palette.surface2,
          },
        },
        text: {
          color: palette.ink,
          "&:hover": { backgroundColor: palette.surface2 },
        },
      },
    },
    MuiIconButton: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          "&.Mui-focusVisible": focusRing,
          "&:hover": { backgroundColor: palette.surface2 },
          "@media (max-width: 599.95px)": {
            minWidth: 44,
            minHeight: 44,
          },
        },
      },
    },
    MuiTextField: {
      defaultProps: { size: "small" },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          backgroundColor: palette.surface1,
          "&:hover .MuiOutlinedInput-notchedOutline": {
            borderColor: palette.inkMuted,
          },
          "&.Mui-focused .MuiOutlinedInput-notchedOutline": {
            borderColor: palette.accent,
            borderWidth: 2,
          },
          "&.Mui-disabled": {
            backgroundColor: palette.surface2,
          },
          "& input::placeholder, & textarea::placeholder": {
            color: palette.inkMuted,
            opacity: 1,
          },
          "@media (max-width: 599.95px)": {
            minHeight: 44,
          },
        },
        notchedOutline: {
          borderColor: palette.lineStrong,
        },
      },
    },
    MuiInputLabel: {
      styleOverrides: {
        root: {
          fontSize: "0.9375rem",
          color: palette.inkMuted,
          "&.Mui-focused": { color: palette.accent },
        },
      },
    },
    MuiFormHelperText: {
      styleOverrides: {
        root: { marginInline: 0, fontSize: "0.875rem" },
      },
    },
    MuiTableContainer: {
      styleOverrides: {
        root: {
          borderRadius: radii.panel,
          border: `1px solid ${palette.line}`,
          backgroundColor: palette.surface1,
          boxShadow: "none",
        },
      },
    },
    MuiTable: {
      styleOverrides: {
        root: {
          borderCollapse: "separate",
          borderSpacing: 0,
        },
      },
    },
    MuiTableHead: {
      styleOverrides: {
        root: {
          backgroundColor: palette.surface0,
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        root: {
          borderBottom: `1px solid ${palette.line}`,
          paddingBlock: 11,
          paddingInline: 14,
          fontSize: "0.9375rem",
          lineHeight: 1.45,
          "&.MuiTableCell-sizeSmall": {
            paddingBlock: 9,
          },
        },
        head: {
          fontSize: "0.875rem",
          fontWeight: 600,
          letterSpacing: 0,
          textTransform: "none",
          color: palette.inkMuted,
          whiteSpace: "nowrap",
          backgroundColor: palette.surface0,
        },
      },
    },
    MuiTableRow: {
      styleOverrides: {
        root: {
          transition: `background-color ${motion.fast}`,
          "&:hover": { backgroundColor: palette.surface0 },
          "&.MuiTableRow-head:hover": { backgroundColor: palette.surface0 },
          "&:last-child td": { borderBottom: 0 },
        },
      },
    },
    MuiTableSortLabel: {
      styleOverrides: {
        root: {
          "&:hover": { color: palette.ink },
          "&.Mui-active": { color: palette.ink },
          "&.Mui-active .MuiTableSortLabel-icon": { color: palette.accent },
        },
      },
    },
    MuiTablePagination: {
      styleOverrides: {
        root: {
          borderTop: `1px solid ${palette.line}`,
          color: palette.inkMuted,
          fontSize: "0.875rem",
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          fontWeight: 600,
        },
      },
    },
    MuiAlert: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          fontSize: "0.9375rem",
        },
        action: {
          alignItems: "center",
          paddingTop: 8,
        },
      },
    },
    MuiBackdrop: {
      styleOverrides: {
        root: {
          backgroundColor: "rgba(18, 21, 18, 0.50)",
        },
      },
    },
    MuiDialog: {
      styleOverrides: {
        paper: {
          borderRadius: 10,
          border: `1px solid ${palette.line}`,
          backgroundImage: "none",
          boxShadow: "0 24px 64px rgba(18, 21, 18, 0.18)",
        },
      },
    },
    MuiDialogTitle: {
      styleOverrides: {
        root: {
          padding: "20px 24px 8px",
          fontSize: "1.375rem",
          fontWeight: 600,
          letterSpacing: "-0.02em",
        },
      },
    },
    MuiDialogContent: {
      styleOverrides: {
        root: {
          padding: "8px 24px 16px",
        },
      },
    },
    MuiDialogActions: {
      styleOverrides: {
        root: {
          padding: "8px 24px 20px",
          gap: 8,
        },
      },
    },
    MuiMenu: {
      styleOverrides: {
        paper: {
          borderRadius: 6,
          border: `1px solid ${palette.line}`,
          backgroundImage: "none",
          boxShadow: "0 12px 32px rgba(18, 21, 18, 0.12)",
        },
      },
    },
    MuiMenuItem: {
      styleOverrides: {
        root: {
          minHeight: 42,
          fontSize: "0.9375rem",
          "@media (max-width: 599.95px)": {
            minHeight: 44,
          },
          "&:hover": { backgroundColor: palette.surface2 },
          "&.Mui-selected": { backgroundColor: palette.surface2 },
          "&.Mui-selected:hover": { backgroundColor: palette.surface3 },
        },
      },
    },
    MuiTooltip: {
      styleOverrides: {
        tooltip: {
          backgroundColor: palette.ink,
          color: palette.onDark,
          borderRadius: radii.control,
          fontSize: "0.875rem",
        },
      },
    },
    MuiTabs: {
      styleOverrides: {
        root: { minHeight: 46 },
        indicator: { backgroundColor: palette.accent, height: 2 },
      },
    },
    MuiTab: {
      styleOverrides: {
        root: {
          minHeight: 46,
          minWidth: 0,
          paddingInline: 14,
          fontSize: "0.9375rem",
          fontWeight: 500,
          color: palette.inkMuted,
          textTransform: "none",
          "&.Mui-selected": { color: palette.ink, fontWeight: 600 },
        },
      },
    },
    MuiLinearProgress: {
      styleOverrides: {
        root: {
          backgroundColor: palette.surface3,
          height: 3,
          borderRadius: 1,
        },
        bar: {
          backgroundColor: palette.accent,
        },
      },
    },
    MuiSkeleton: {
      styleOverrides: {
        root: {
          backgroundColor: palette.surface3,
        },
      },
    },
    MuiDivider: {
      styleOverrides: {
        root: { borderColor: palette.line },
      },
    },
    MuiListItemButton: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          "&.Mui-focusVisible": focusRing,
          "@media (max-width: 599.95px)": {
            minHeight: 44,
          },
        },
      },
    },
    MuiDrawer: {
      styleOverrides: {
        paper: {
          backgroundImage: "none",
        },
      },
    },
  },
});
