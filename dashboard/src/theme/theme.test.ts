import { describe, expect, it } from "vitest";

import { theme } from "./theme";
import { palette } from "./tokens";

describe("theme the clearing sheet", () => {
  it("memakai cobalt untuk aksi utama dan Host Grotesk, bukan default MUI", () => {
    expect(theme.palette.primary.main).toBe(palette.accent);
    expect(theme.palette.primary.main.toLowerCase()).not.toBe("#1976d2");
    expect(theme.typography.fontFamily).toContain("--font-host-grotesk");
    expect(theme.typography.fontFamily).not.toContain("Roboto");
  });

  it("memakai chalk canvas, white paper, hairline divider, dan emerald tied", () => {
    expect(theme.palette.background.default).toBe(palette.surface0);
    expect(theme.palette.background.paper).toBe(palette.surface1);
    expect(theme.palette.divider).toBe(palette.line);
    expect(theme.palette.success.main).toBe(palette.tieDeep);
    expect(theme.palette.error.main).toBe(palette.danger);
  });

  it("memakai radius kontrol 4px dan panel 8px", () => {
    expect(theme.shape.borderRadius).toBe(4);
    expect(theme.components?.MuiPaper?.styleOverrides?.root).toMatchObject({
      borderRadius: 8,
      boxShadow: "none",
    });
  });
});
