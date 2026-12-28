import { describe, expect, it } from "vitest";
import { schemeNames, STYLE_SWATCHES } from "./lookOptions";

describe("look options", () => {
  it("lists the six styles with four swatches each", () => {
    expect(STYLE_SWATCHES.map((s) => s.id)).toEqual(["graphite", "redpencil", "slate", "studio", "terminal", "soft"]);
    expect(STYLE_SWATCHES.every((s) => s.colors.length === 4)).toBe(true);
  });
  it("names each scheme for the mode", () => {
    const named = (mode: "light" | "dark") => schemeNames(mode).find((s) => s.value === "dracula")?.label;
    expect(named("light")).toBe("Alucard");
    expect(named("dark")).toBe("Dracula");
    expect(schemeNames("light")).toHaveLength(10);
  });
});
