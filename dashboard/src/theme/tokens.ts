export const ledgerPalette = {
  paper: "#F7F3EA",
  paperRaised: "#FFFCF6",
  paperMuted: "#EFE9DC",
  ink: "#1D1C19",
  inkMuted: "#5B574D",
  inkFaint: "#7D786C",
  rule: "#D7D0C0",
  ruleStrong: "#B8B09F",
  green: "#1E5740",
  greenDark: "#153F2F",
  greenSoft: "#E3EEE7",
  rust: "#A8442A",
  rustSoft: "#F5E4DC",
  ochre: "#8A641C",
  ochreSoft: "#F3EAD5",
  slate: "#3E5A66",
  slateSoft: "#E5EDF0",
  danger: "#A8322A",
} as const;

export const fontFamilies = {
  sans: 'var(--font-plex-sans), "Helvetica Neue", Arial, sans-serif',
  mono: 'var(--font-plex-mono), "SFMono-Regular", Consolas, monospace',
} as const;

export const radii = {
  control: 4,
  panel: 6,
} as const;

export const motion = {
  fast: "140ms cubic-bezier(0.2, 0, 0, 1)",
} as const;
