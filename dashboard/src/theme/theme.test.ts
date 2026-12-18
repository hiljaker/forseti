import { describe, expect, it } from "vitest";

import { theme } from "./theme";
import { palette } from "./tokens";

describe("theme the exact instrument", () => {
  it("tidak memakai default MUI blue dan Roboto", () => {
    expect(theme.palette.primary.main).toBe(palette.ink);
    expect(theme.palette.primary.main.toLowerCase()).not.toBe("#1976d2");
    expect(theme.typography.fontFamily).toContain("--font-manrope");
    expect(theme.typography.fontFamily).not.toContain("Roboto");
  });

  it("memakai neutral near-white, hairline divider, dan satu aksen olive", () => {
    expect(theme.palette.background.default).toBe(palette.surface0);
    expect(theme.palette.background.paper).toBe(palette.surface1);
    expect(theme.palette.divider).toBe(palette.line);
    expect(theme.palette.secondary.light).toBe(palette.tieAccent);
    expect(theme.palette.error.main).toBe(palette.danger);
  });

  it("memakai radius kontrol 8px dan panel 14px", () => {
    expect(theme.shape.borderRadius).toBe(8);
    expect(theme.components?.MuiPaper?.styleOverrides?.root).toMatchObject({
      borderRadius: 14,
      boxShadow: "none",
    });
  });
});
