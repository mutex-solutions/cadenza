import { describe, expect, it } from "vitest";
import { SCHEMES, STYLES } from "@cadenza/tokens";
import { agentColor, colorsFor, DEFAULT_LOOK, lookColors, mix, readLookPrefs, type Colors } from "./palette";

/** WCAG relative luminance of #RRGGBB. */
function luminance(hex: string): number {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const [r, g, b] = c.map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

describe("colorsFor", () => {
  it.each([
    ["auto", "dark", "dark"],
    ["auto", "light", "light"],
    ["auto", null, "light"],
    ["dark", "light", "dark"],
    ["light", "dark", "light"],
  ] as const)("appearance %s on a %s phone is %s", (appearance, system, want) => {
    expect(colorsFor(appearance, system).scheme).toBe(want);
  });
});

describe("the chosen one of a few in the dark", () => {
  it.each(SCHEMES.map((s) => s.id))("stands out from its track in %s", (scheme) => {
    const c = lookColors({ ...DEFAULT_LOOK, scheme }, "dark");
    expect(contrast(c.edge, c.surface)).toBeGreaterThanOrEqual(2);
    expect(contrast(c.text, c.segment)).toBeGreaterThanOrEqual(4.5);
  });
});

describe("text contrast (4.5:1 in every scheme, tinted cards included)", () => {
  const pairs: [Exclude<keyof Colors, "agents">, Exclude<keyof Colors, "agents">][] = [
    ["text", "bg"],
    ["text", "sheet"],
    ["text2", "bg"],
    ["muted", "bg"],
    ["muted", "sheet"],
    ["accentInk", "bg"],
    ["accentInk", "accentSoft"],
    ["text", "accentSoft"],
    ["accentText", "accent"],
    ["danger", "dangerSoft"],
    ["onInk", "ink"],
    ["text2", "sheet"],
  ];
  for (const scheme of ["light", "dark"] as const) {
    const { colors } = colorsFor(scheme, null);
    it.each(pairs)(`${scheme}: %s on %s`, (fg, bg) => {
      expect(contrast(colors[fg], colors[bg])).toBeGreaterThanOrEqual(4.5);
    });
  }
});

describe("muted text on a fill", () => {
  const looks = STYLES.flatMap((style) =>
    (style.takesScheme ? SCHEMES : SCHEMES.slice(0, 1)).flatMap((s) =>
      (["light", "dark"] as const).map(
        (mode) => [`${style.id}, ${s.id}, ${mode}`, { ...DEFAULT_LOOK, style: style.id, scheme: s.id }, mode] as const,
      ),
    ),
  );
  it.each(looks)("%s: reads on a tinted card and on a disabled button", (_name, look, mode) => {
    const c = lookColors(look, mode);
    expect(contrast(c.mutedOnFill, c.accentSoft)).toBeGreaterThanOrEqual(4.5);
    expect(contrast(c.mutedOnFill, c.surface)).toBeGreaterThanOrEqual(4.5);
  });
});

describe("mixed colours (color-mix)", () => {
  it("mixes like CSS color-mix in srgb", () => {
    expect(mix("#FFFFFF", 50, "#000000")).toBe("#808080");
    expect(mix("#111114", 100, "#E9E9EE")).toBe("#111114");
  });

  it("gives the computed lines and fills in dark", () => {
    const { colors } = colorsFor("dark", null);
    expect(colors.line).toBe("#2F2F33");
    expect(colors.sheet2).toBe("#1E1E21");
    expect(colors.surface).toBe("#2B2B2E");
  });

  it("primary buttons are ink, not the accent (black in light, near-white in dark)", () => {
    expect(colorsFor("light", null).colors.ink).toBe("#0C0C0E");
    expect(colorsFor("dark", null).colors.ink).toBe("#E9E9EE");
  });
});

describe("agentColor", () => {
  it("colours Claude Code, Codex and Gemini like their badges", () => {
    const { colors } = colorsFor("dark", null);
    expect(agentColor(colors, "claude-code")).toBe(colors.agents.a1);
    expect(agentColor(colors, "Codex")).toBe(colors.agents.a2);
    expect(agentColor(colors, "gemini")).toBe(colors.agents.a3);
    expect(agentColor(colors, "cursor")).toBe(colors.text2);
  });
});

describe("looks (Style and Colours)", () => {
  it("reads a saved look, falling back to Terminal · Cadenza for unknown or broken values", () => {
    expect(readLookPrefs('{"style":"slate","scheme":"nord"}')).toEqual({ style: "slate", scheme: "nord", font: "geist", textSize: "m" });
    expect(readLookPrefs('{"style":"neon","scheme":"x"}')).toEqual({ style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" });
    expect(readLookPrefs("{oops")).toEqual({ style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" });
    expect(readLookPrefs('{"font":"plex"}').font).toBe("plex");
    expect(readLookPrefs('{"textSize":"l"}').textSize).toBe("l");
    expect(readLookPrefs(null)).toEqual({ style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" });
  });
  it("gives Terminal the scheme's colours and other styles their own", () => {
    expect(lookColors({ style: "terminal", scheme: "nord", font: "geist", textSize: "m" }, "dark").bg).toBe("#242933");
    expect(lookColors({ style: "graphite", scheme: "nord", font: "geist", textSize: "m" }, "light").bg).toBe("#F1F1F1");
    expect(lookColors({ style: "graphite", scheme: "nord", font: "geist", textSize: "m" }, "light").accent).toBe("#1F62D6");
    expect(colorsFor("dark", "light", { style: "terminal", scheme: "nord", font: "geist", textSize: "m" }).scheme).toBe("dark");
  });
});
