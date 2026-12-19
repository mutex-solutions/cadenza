import { describe, expect, it } from "vitest";
import { schemeSwatches, STYLE_SWATCHES } from "./lookOptions";

describe("look options", () => {
  it("lists the six styles with four swatches each", () => {
    expect(STYLE_SWATCHES.map((s) => s.id)).toEqual(["graphite", "redpencil", "slate", "studio", "terminal", "soft"]);
    expect(STYLE_SWATCHES.every((s) => s.colors.length === 4)).toBe(true);
  });
  it("names each scheme for the mode, as the mock does", () => {
    const light = schemeSwatches("light").find((s) => s.id === "dracula");
    const dark = schemeSwatches("dark").find((s) => s.id === "dracula");
    expect(light?.name).toBe("Alucard");
    expect(dark?.name).toBe("Dracula");
    expect(schemeSwatches("light")).toHaveLength(10);
    expect(light?.colors).toHaveLength(5);
  });
});
