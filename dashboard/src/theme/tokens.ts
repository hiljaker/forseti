// "The Exact Instrument": near-white neutral scale, ink-black counterweight,
// and one acid-olive tie accent used only where it means tied/verified.
export const palette = {
  surface0: "#FAFAFA",
  surface1: "#FFFFFF",
  surface2: "#F2F2F2",
  surface3: "#E6E6E6",
  ink: "#111111",
  inkSoft: "#2A2A2A",
  inkMuted: "#5A5A5A",
  inkFaint: "#8A8A8A",
  line: "#E7E7E7",
  lineStrong: "#CFCFCF",
  darkRaised: "#1A1A1A",
  darkLine: "#2E2E2E",
  onDark: "#FAFAFA",
  onDarkMuted: "#A3A3A3",
  tieAccent: "#A6C23F",
  tieDeep: "#4D6112",
  tieSoft: "#F2F7E2",
  danger: "#B42318",
  dangerSoft: "#FBEAE8",
  warning: "#A15C07",
  warningSoft: "#FBF2E1",
  info: "#4B5563",
} as const;

export const fontFamilies = {
  sans: 'var(--font-manrope), "Helvetica Neue", Arial, sans-serif',
  mono: 'var(--font-azeret-mono), "SFMono-Regular", Consolas, monospace',
} as const;

export const radii = {
  small: 6,
  control: 8,
  panel: 14,
  pill: 999,
} as const;

export const motion = {
  fast: "160ms cubic-bezier(0.2, 0, 0, 1)",
  slow: "240ms cubic-bezier(0.2, 0, 0, 1)",
} as const;

export const layout = {
  railWidth: 212,
  topbarHeight: 60,
  contentMaxWidth: 1480,
} as const;
