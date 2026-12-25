import { describe, expect, it } from "vitest";
import { contrast, mix, parseHex } from "./color.ts";
import { themeCss } from "./css.ts";
import { FONT_PAIRS } from "./fonts.ts";
import { FONT_PAIR_IDS, SCHEME_IDS } from "./ids.ts";
import { DEFAULT_LOOK, modeOf, readLook } from "./look.ts";
import { resolve } from "./mixes.ts";
import { contrastFailures } from "./test/readability.ts";
import { SCHEMES } from "./schemes.ts";

describe("colour arithmetic", () => {
  it("parses #RRGGBB and refuses anything else", () => {
    expect(parseHex("#5B3DF5")).toEqual([0x5b, 0x3d, 0xf5]);
    expect(() => parseHex("#fff")).toThrow("not a #RRGGBB colour");
    expect(() => parseHex("red")).toThrow();
  });

  it("mixes like CSS color-mix in sRGB", () => {
    expect(mix("#FFFFFF", 0.5, "#000000")).toBe("#808080");
    expect(mix("#FF0000", 1, "#0000FF")).toBe("#FF0000");
    expect(mix("#FF0000", 0, "#0000FF")).toBe("#0000FF");
  });

  it("computes WCAG contrast", () => {
    expect(contrast("#000000", "#FFFFFF")).toBeCloseTo(21, 5);
    expect(contrast("#777777", "#FFFFFF")).toBeCloseTo(4.48, 2);
    expect(contrast("#123456", "#123456")).toBe(1);
  });
});

describe("schemes", () => {
  it("has the ten schemes, each with a light and a dark name", () => {
    expect(SCHEMES.map((s) => s.id)).toEqual([
      "cadenza",
      "dracula",
      "catppuccin",
      "tokyonight",
      "gruvbox",
      "solarized",
      "nord",
      "onedark",
      "github",
      "rosepine",
    ]);
    expect(SCHEMES.map((s) => s.id)).toEqual(SCHEME_IDS);
    const catppuccin = SCHEMES.find((s) => s.id === "catppuccin");
    expect(catppuccin?.light.name).toBe("Catppuccin Latte");
    expect(catppuccin?.dark.name).toBe("Catppuccin Mocha");
  });

  it.each(SCHEMES.map((s) => [s.id, s] as const))("%s: every text passes 4.5:1 on what it sits on", (_id, scheme) => {
    expect(contrastFailures(scheme)).toEqual([]);
  });

  it("finds a failing pair", () => {
    const bad = { ...SCHEMES[0]!, light: { name: "x", colors: { ...SCHEMES[0]!.light.colors, muted: "#BBBBBB" } } };
    expect(contrastFailures(bad)).toContainEqual(expect.objectContaining({ mode: "light", text: "muted", on: "sheet" }));
  });

  it("resolves the mixed colours", () => {
    const c = resolve(SCHEMES[0]!.light.colors);
    expect(c.pencilSoft).toBe(mix(c.pencil, 0.15, c.sheet));
    expect(c.line).toMatch(/^#[0-9A-F]{6}$/);
  });
});

describe("fonts", () => {
  it("has the four pairs, Geist first", () => {
    expect(FONT_PAIRS.map((f) => f.id)).toEqual(["geist", "plex", "jetbrains", "fira"]);
    expect(FONT_PAIRS.map((f) => f.id)).toEqual(FONT_PAIR_IDS);
    for (const f of FONT_PAIRS) expect(f.mono).toMatch(/monospace$/);
  });
});

describe("look", () => {
  it("reads a saved look and drops unknown values", () => {
    expect(readLook(null)).toEqual(DEFAULT_LOOK);
    expect(readLook("{broken")).toEqual(DEFAULT_LOOK);
    expect(readLook("null")).toEqual(DEFAULT_LOOK);
    expect(readLook(JSON.stringify({ scheme: "nord", font: "fira", appearance: "dark" }))).toEqual({
      style: "terminal",
      scheme: "nord",
      font: "fira",
      appearance: "dark",
    });
    expect(readLook(JSON.stringify({ scheme: "neon", font: 3, appearance: "dim" }))).toEqual(DEFAULT_LOOK);
    expect(readLook(JSON.stringify({ style: "slate" })).style).toBe("slate");
    expect(readLook(JSON.stringify({ style: "neon" })).style).toBe("terminal");
  });

  it("picks light or dark", () => {
    expect(modeOf({ ...DEFAULT_LOOK, appearance: "auto" }, true)).toBe("dark");
    expect(modeOf({ ...DEFAULT_LOOK, appearance: "auto" }, false)).toBe("light");
    expect(modeOf({ ...DEFAULT_LOOK, appearance: "light" }, true)).toBe("light");
  });
});

describe("themeCss", () => {
  const css = themeCss();
  it("styles bare :root with the default scheme and font", () => {
    expect(css).toContain(':root,:root[data-scheme="cadenza"]{--bg:#F4F4F5;');
    expect(css).toContain(':root,:root[data-font="geist"]{--mono:"Geist Mono Variable"');
  });
  it("has a light and a dark rule per scheme, and the mixes", () => {
    for (const s of SCHEMES) {
      expect(css).toContain(`[data-scheme="${s.id}"]{`);
      expect(css).toContain(`[data-scheme="${s.id}"][data-mode="dark"]{`);
    }
    expect(css).toContain("--pencilSoft:color-mix(in srgb,var(--pencil) 15%,var(--sheet));");
  });
});
