// "The Clearing Sheet": chalk canvas, white working paper, ink masthead,
// cobalt marking ink for interaction, emerald only for matched/verified.
export const palette = {
  surface0: "#F2F1EC",
  surface1: "#FFFFFF",
  surface2: "#EAE8E0",
  surface3: "#DCD9CE",
  ink: "#121512",
  inkSoft: "#2A2E29",
  inkMuted: "#5A615A",
  inkFaint: "#8C928B",
  line: "#DCD9CF",
  lineStrong: "#B9B7AC",
  darkRaised: "#1E231E",
  darkLine: "#343A33",
  onDark: "#F7F5ED",
  onDarkMuted: "#A6ADA5",
  accent: "#1D3CC9",
  accentHover: "#152DA3",
  accentSoft: "#E9EDFC",
  accentOnDark: "#A9B8FF",
  tieAccent: "#177A55",
  tieDeep: "#0F5C3E",
  tieSoft: "#E8F4EE",
  successOnDark: "#7AD9AE",
  danger: "#B42318",
  dangerSoft: "#FBEAE8",
  dangerOnDark: "#FF9B8C",
  warning: "#976000",
  warningSoft: "#FBF0DD",
  info: "#59636E",
} as const;

export const fontFamilies = {
  sans: 'var(--font-host-grotesk), "Helvetica Neue", Arial, sans-serif',
  mono: 'var(--font-geist-mono), "SFMono-Regular", Consolas, monospace',
} as const;

export const radii = {
  small: 2,
  control: 4,
  panel: 8,
  pill: 999,
} as const;

export const motion = {
  fast: "140ms cubic-bezier(0.2, 0, 0, 1)",
  slow: "220ms cubic-bezier(0.2, 0, 0, 1)",
} as const;

export const layout = {
  topbarHeight: 64,
  contentMaxWidth: 1440,
} as const;
