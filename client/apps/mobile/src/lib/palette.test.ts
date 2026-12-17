import { describe, expect, it } from "vitest";
import { colorsFor, type Colors } from "./palette";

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

describe("text contrast (plan §5.5: 4.5:1 in every scheme, tinted cards included)", () => {
  const pairs: [keyof Colors, keyof Colors][] = [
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
  ];
  for (const scheme of ["light", "dark"] as const) {
    const { colors } = colorsFor(scheme, null);
    it.each(pairs)(`${scheme}: %s on %s`, (fg, bg) => {
      expect(contrast(colors[fg], colors[bg])).toBeGreaterThanOrEqual(4.5);
    });
  }
});
