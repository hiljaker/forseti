import { describe, expect, it } from "vitest";

import { theme } from "./theme";
import { ledgerPalette } from "./tokens";

describe("theme ledger room", () => {
  it("tidak memakai default MUI blue dan Roboto", () => {
    expect(theme.palette.primary.main).toBe(ledgerPalette.green);
    expect(theme.palette.primary.main.toLowerCase()).not.toBe("#1976d2");
    expect(theme.typography.fontFamily).toContain("--font-plex-sans");
    expect(theme.typography.fontFamily).not.toContain("Roboto");
  });

  it("memakai background kertas hangat dan hairline divider", () => {
    expect(theme.palette.background.default).toBe(ledgerPalette.paper);
    expect(theme.palette.divider).toBe(ledgerPalette.rule);
  });
});
