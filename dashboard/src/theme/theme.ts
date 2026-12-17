import { createTheme } from "@mui/material/styles";

import { fontFamilies, ledgerPalette, motion, radii } from "./tokens";

const focusRing = {
  outline: `2px solid ${ledgerPalette.green}`,
  outlineOffset: 2,
} as const;

export const theme = createTheme({
  cssVariables: true,
  palette: {
    mode: "light",
    primary: {
      main: ledgerPalette.green,
      dark: ledgerPalette.greenDark,
      light: ledgerPalette.greenSoft,
      contrastText: ledgerPalette.paperRaised,
    },
    secondary: {
      main: ledgerPalette.rust,
      contrastText: ledgerPalette.paperRaised,
    },
    background: {
      default: ledgerPalette.paper,
      paper: ledgerPalette.paperRaised,
    },
    text: {
      primary: ledgerPalette.ink,
      secondary: ledgerPalette.inkMuted,
      disabled: ledgerPalette.inkFaint,
    },
    divider: ledgerPalette.rule,
    error: { main: ledgerPalette.danger },
    warning: { main: ledgerPalette.ochre },
    success: { main: ledgerPalette.green },
    info: { main: ledgerPalette.slate },
  },
  typography: {
    fontFamily: fontFamilies.sans,
    fontSize: 14,
    h1: { fontSize: "1.75rem", fontWeight: 600, lineHeight: 1.2, letterSpacing: "-0.02em" },
    h2: { fontSize: "1.35rem", fontWeight: 600, lineHeight: 1.25, letterSpacing: "-0.015em" },
    h3: { fontSize: "1.125rem", fontWeight: 600, lineHeight: 1.3, letterSpacing: "-0.01em" },
    h4: { fontSize: "1rem", fontWeight: 600, lineHeight: 1.35 },
    h5: { fontSize: "0.9375rem", fontWeight: 600, lineHeight: 1.4 },
    h6: { fontSize: "0.875rem", fontWeight: 600, lineHeight: 1.4 },
    subtitle1: { fontSize: "0.9375rem", fontWeight: 600 },
    subtitle2: { fontSize: "0.8125rem", fontWeight: 600 },
    body1: { fontSize: "0.875rem", lineHeight: 1.55 },
    body2: { fontSize: "0.8125rem", lineHeight: 1.5 },
    caption: { fontSize: "0.75rem", lineHeight: 1.4 },
    overline: { fontSize: "0.6875rem", fontWeight: 600, letterSpacing: "0.04em", textTransform: "none" },
    button: { fontSize: "0.8125rem", fontWeight: 600, letterSpacing: 0, textTransform: "none" },
  },
  shape: {
    borderRadius: radii.control,
  },
  transitions: {
    duration: {
      shortest: 120,
      shorter: 140,
      short: 160,
      standard: 180,
    },
  },
  components: {
    MuiCssBaseline: {
      styleOverrides: {
        "html": {
          colorScheme: "light",
          backgroundColor: ledgerPalette.paper,
        },
        "body": {
          backgroundColor: ledgerPalette.paper,
          color: ledgerPalette.ink,
          fontVariantNumeric: "tabular-nums",
          WebkitFontSmoothing: "antialiased",
          MozOsxFontSmoothing: "grayscale",
        },
        "::selection": {
          backgroundColor: ledgerPalette.green,
          color: ledgerPalette.paperRaised,
        },
        ":focus-visible": focusRing,
        "a": {
          color: "inherit",
          textUnderlineOffset: "3px",
        },
        ".link-quiet": {
          color: "inherit",
          textDecoration: "none",
          "&:hover": { textDecoration: "underline", textUnderlineOffset: "3px" },
        },
        ".link-accent": {
          color: ledgerPalette.green,
          textDecoration: "none",
          fontWeight: 600,
          "&:hover": { textDecoration: "underline", textUnderlineOffset: "3px" },
        },
        ".mono": {
          fontFamily: fontFamilies.mono,
          fontVariantNumeric: "tabular-nums",
        },
        ".numeric": {
          fontVariantNumeric: "tabular-nums",
        },
        "*": {
          scrollbarWidth: "thin",
          scrollbarColor: `${ledgerPalette.ruleStrong} transparent`,
        },
        "*::-webkit-scrollbar": {
          width: 10,
          height: 10,
        },
        "*::-webkit-scrollbar-thumb": {
          backgroundColor: ledgerPalette.ruleStrong,
          borderRadius: 8,
          border: `2px solid ${ledgerPalette.paper}`,
        },
        "*::-webkit-scrollbar-track": {
          backgroundColor: "transparent",
        },
      },
    },
    MuiPaper: {
      defaultProps: { elevation: 0 },
      styleOverrides: {
        root: {
          backgroundImage: "none",
          border: `1px solid ${ledgerPalette.rule}`,
        },
      },
    },
    MuiAppBar: {
      defaultProps: { elevation: 0, color: "transparent" },
      styleOverrides: {
        root: {
          backgroundColor: ledgerPalette.paperRaised,
          color: ledgerPalette.ink,
          borderBottom: `1px solid ${ledgerPalette.rule}`,
        },
      },
    },
    MuiButton: {
      defaultProps: { disableElevation: true },
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          minHeight: 34,
          paddingInline: 14,
          "&.Mui-focusVisible": focusRing,
        },
        containedPrimary: {
          "&:hover": { backgroundColor: ledgerPalette.greenDark },
        },
        outlined: {
          borderColor: ledgerPalette.ruleStrong,
          "&:hover": {
            borderColor: ledgerPalette.inkMuted,
            backgroundColor: ledgerPalette.paperMuted,
          },
        },
      },
    },
    MuiIconButton: {
      styleOverrides: {
        root: {
          borderRadius: radii.control,
          "&.Mui-focusVisible": focusRing,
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
          backgroundColor: ledgerPalette.paperRaised,
          "&:hover .MuiOutlinedInput-notchedOutline": {
            borderColor: ledgerPalette.ruleStrong,
          },
          "&.Mui-focused .MuiOutlinedInput-notchedOutline": {
            borderColor: ledgerPalette.green,
            borderWidth: 2,
          },
        },
        notchedOutline: {
          borderColor: ledgerPalette.rule,
        },
      },
    },
    MuiInputLabel: {
      styleOverrides: {
        root: {
          fontSize: "0.8125rem",
          "&.Mui-focused": { color: ledgerPalette.green },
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
          border: `1px solid ${ledgerPalette.rule}`,
          backgroundColor: ledgerPalette.paperRaised,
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
          backgroundColor: ledgerPalette.paperMuted,
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        root: {
          borderBottom: `1px solid ${ledgerPalette.rule}`,
          paddingBlock: 8,
          paddingInline: 12,
        },
        head: {
          fontSize: "0.6875rem",
          fontWeight: 600,
          letterSpacing: "0.04em",
          textTransform: "uppercase",
          color: ledgerPalette.inkMuted,
          whiteSpace: "nowrap",
        },
      },
    },
    MuiTableRow: {
      styleOverrides: {
        root: {
          transition: `background-color ${motion.fast}`,
          "&:hover": { backgroundColor: ledgerPalette.paper },
          "&:last-child td": { borderBottom: 0 },
        },
      },
    },
    MuiTableSortLabel: {
      styleOverrides: {
        root: {
          "&.Mui-active": { color: ledgerPalette.ink },
          "&.Mui-active .MuiTableSortLabel-icon": { color: ledgerPalette.green },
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
          border: `1px solid currentColor`,
        },
      },
    },
    MuiDialog: {
      styleOverrides: {
        paper: {
          borderRadius: radii.panel,
          border: `1px solid ${ledgerPalette.rule}`,
        },
      },
    },
    MuiMenu: {
      styleOverrides: {
        paper: {
          borderRadius: radii.panel,
          border: `1px solid ${ledgerPalette.rule}`,
        },
      },
    },
    MuiTooltip: {
      styleOverrides: {
        tooltip: {
          backgroundColor: ledgerPalette.ink,
          color: ledgerPalette.paperRaised,
          borderRadius: radii.control,
          fontSize: "0.75rem",
        },
      },
    },
    MuiLinearProgress: {
      styleOverrides: {
        root: {
          backgroundColor: ledgerPalette.paperMuted,
          height: 4,
          borderRadius: 2,
        },
        bar: {
          backgroundColor: ledgerPalette.green,
        },
      },
    },
    MuiSkeleton: {
      styleOverrides: {
        root: {
          backgroundColor: ledgerPalette.paperMuted,
        },
      },
    },
  },
});
