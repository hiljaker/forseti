import { createTheme } from "@mui/material/styles";

import { fontFamilies, motion, palette, radii } from "./tokens";

const focusRing = {
  outline: `2px solid ${palette.ink}`,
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
      main: palette.ink,
      dark: "#000000",
      light: palette.surface2,
      contrastText: palette.onDark,
    },
    secondary: {
      main: palette.tieDeep,
      dark: "#3A4A0D",
      light: palette.tieAccent,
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
    fontSize: 14,
    h1: { fontSize: "2rem", fontWeight: 600, lineHeight: 1.05, letterSpacing: "-0.035em" },
    h2: { fontSize: "1.5rem", fontWeight: 600, lineHeight: 1.15, letterSpacing: "-0.03em" },
    h3: { fontSize: "1.125rem", fontWeight: 600, lineHeight: 1.25, letterSpacing: "-0.02em" },
    h4: { fontSize: "1rem", fontWeight: 600, lineHeight: 1.3, letterSpacing: "-0.015em" },
    h5: { fontSize: "0.9375rem", fontWeight: 600, lineHeight: 1.35 },
    h6: { fontSize: "0.875rem", fontWeight: 600, lineHeight: 1.4 },
    subtitle1: { fontSize: "0.9375rem", fontWeight: 600 },
    subtitle2: { fontSize: "0.8125rem", fontWeight: 600 },
    body1: { fontSize: "0.875rem", lineHeight: 1.55 },
    body2: { fontSize: "0.8125rem", lineHeight: 1.5 },
    caption: { fontSize: "0.75rem", lineHeight: 1.4 },
    overline: {
      fontSize: "0.6875rem",
      fontWeight: 600,
      letterSpacing: "0.06em",
      textTransform: "uppercase",
      lineHeight: 1.3,
    },
    button: { fontSize: "0.8125rem", fontWeight: 600, letterSpacing: 0, textTransform: "none" },
  },
  shape: {
    borderRadius: radii.control,
  },
  transitions: {
    duration: {
      shortest: 140,
      shorter: 160,
      short: 180,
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
          backgroundColor: palette.tieAccent,
          color: palette.ink,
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
          color: palette.ink,
          textDecoration: "underline",
          textDecorationColor: palette.lineStrong,
          textUnderlineOffset: "3px",
          fontWeight: 600,
          "&:hover": { textDecorationColor: palette.ink },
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
          borderRadius: 8,
          border: `2px solid ${palette.surface0}`,
        },
        "*::-webkit-scrollbar-track": {
          backgroundColor: "transparent",
        },
        "@keyframes forseti-tie-fill": {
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
      defaultProps: { elevation: 0, color: "transparent" },
      styleOverrides: {
        root: {
          backgroundColor: palette.surface0,
          color: palette.ink,
          backgroundImage: "none",
          borderBottom: `1px solid ${palette.line}`,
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
            minHeight: 30,
            paddingInline: 12,
            fontSize: "0.78125rem",
          },
          "&.MuiButton-sizeLarge": {
            minHeight: 44,
            paddingInline: 20,
            fontSize: "0.875rem",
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
          backgroundColor: palette.ink,
          color: palette.onDark,
          "&::before": {
            content: '""',
            width: 8,
            height: 8,
            borderRadius: "50%",
            border: `2px solid ${palette.tieAccent}`,
            display: "inline-block",
            flexShrink: 0,
            marginRight: 4,
          },
          "&:hover": { backgroundColor: palette.inkSoft },
          "&.Mui-disabled": {
            backgroundColor: palette.surface3,
            color: palette.inkMuted,
            "&::before": { borderColor: palette.inkFaint },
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
            borderColor: palette.ink,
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
          fontSize: "0.8125rem",
          color: palette.inkMuted,
          "&.Mui-focused": { color: palette.ink },
        },
      },
    },
    MuiFormHelperText: {
      styleOverrides: {
        root: { marginInline: 0, fontSize: "0.75rem" },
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
          paddingBlock: 10,
          paddingInline: 14,
          fontSize: "0.8125rem",
          lineHeight: 1.45,
          "&.MuiTableCell-sizeSmall": {
            paddingBlock: 8,
          },
        },
        head: {
          fontSize: "0.6875rem",
          fontWeight: 600,
          letterSpacing: "0.06em",
          textTransform: "uppercase",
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
          "&.Mui-active .MuiTableSortLabel-icon": { color: palette.ink },
        },
      },
    },
    MuiTablePagination: {
      styleOverrides: {
        root: {
          borderTop: `1px solid ${palette.line}`,
          color: palette.inkMuted,
          fontSize: "0.75rem",
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          borderRadius: radii.small,
          fontWeight: 600,
        },
      },
    },
    MuiAlert: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          fontSize: "0.8125rem",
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
          backgroundColor: "rgba(17, 17, 17, 0.40)",
        },
      },
    },
    MuiDialog: {
      styleOverrides: {
        paper: {
          borderRadius: radii.panel,
          border: `1px solid ${palette.line}`,
          backgroundImage: "none",
          boxShadow: "0 18px 48px rgba(17, 17, 17, 0.12)",
        },
      },
    },
    MuiDialogTitle: {
      styleOverrides: {
        root: {
          padding: "20px 24px 8px",
          fontSize: "1.125rem",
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
          borderRadius: 12,
          border: `1px solid ${palette.line}`,
          backgroundImage: "none",
          boxShadow: "0 12px 32px rgba(17, 17, 17, 0.10)",
        },
      },
    },
    MuiMenuItem: {
      styleOverrides: {
        root: {
          minHeight: 38,
          fontSize: "0.8125rem",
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
          borderRadius: radii.small,
          fontSize: "0.75rem",
        },
      },
    },
    MuiTabs: {
      styleOverrides: {
        root: { minHeight: 44 },
        indicator: { backgroundColor: palette.ink, height: 2 },
      },
    },
    MuiTab: {
      styleOverrides: {
        root: {
          minHeight: 44,
          minWidth: 0,
          paddingInline: 14,
          fontSize: "0.8125rem",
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
          borderRadius: 2,
        },
        bar: {
          backgroundColor: palette.tieAccent,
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
