import { describe, expect, it } from "vitest";
import { LOOKS, putOn } from "./test/looks.ts";
import { contrast, parseColor, textOn, textScale, themeColors } from "./theme-colors.ts";

describe("the theme's colors for drawings", () => {
  it("covers every scheme and style, light and dark", () => {
    expect(LOOKS.length).toBeGreaterThanOrEqual(30);
  });

  it.each(LOOKS)("can be read in $name", (look) => {
    const { el, done } = putOn(look);
    const c = themeColors(el);
    expect(el.childNodes).toHaveLength(0);
    expect([c.dark, c.bg, c.ink]).toEqual([look.dark, look.vars.bg.toLowerCase(), look.vars.text.toLowerCase()]);
    expect(new Set(c.hues).size).toBe(8);
    for (const hue of c.hues) {
      expect(contrast(hue, c.bg)).toBeGreaterThanOrEqual(4.45);
      for (const part of [0.1, 0.18, 0.4]) expect(contrast(c.ink, c.tint(hue, part))).toBeGreaterThanOrEqual(4.45);
    }
    expect(contrast(c.ink, c.surface)).toBeGreaterThanOrEqual(4.45);
    expect(contrast(c.muted, c.bg)).toBeGreaterThanOrEqual(4.45);
    done();
  });

  it("are the reader's own where those can be read", () => {
    const { el, done } = putOn(LOOKS.find((l) => l.name === "Nord, dark")!);
    // The last of the six is the theme's pink, not a paler first one: in a pie the two lie side by side.
    expect(themeColors(el).hues.slice(0, 6)).toEqual(["#88c0d0", "#ebcb8b", "#a3be8c", "#c4a2be", "#d99a86", "#e5a5ad"]);
    done();
  });

  it.each(LOOKS)("start with six that are told apart in $name", (look) => {
    const { el, done } = putOn(look);
    const six = themeColors(el).hues.slice(0, 6);
    const rgb = (color: string) => parseColor(color)!;
    const apart = six.flatMap((a, i) => six.slice(0, i).map((b) => Math.hypot(...[0, 1, 2].map((n) => rgb(a)[n]! - rgb(b)[n]!))));
    expect(Math.min(...apart)).toBeGreaterThanOrEqual(30);
    done();
  });

  it("know how much larger the reader's text is", () => {
    const root = document.documentElement;
    const scale = (size: string) => {
      root.style.fontSize = size;
      return textScale(root);
    };
    expect([scale("14px"), scale("17px"), scale("34px")]).toEqual([1, 1, 2]);
    root.style.fontSize = "";
  });

  it("have a stand-in where the page names none, as in an older phone app", () => {
    const el = document.createElement("div");
    document.body.append(el);
    expect(new Set(themeColors(el).hues).size).toBe(8);
    el.remove();
  });

  it("are read in every form a browser writes them", () => {
    expect(parseColor("rgb(10, 20, 30)")).toEqual([10, 20, 30]);
    expect(parseColor("rgba(10, 20, 30, 0.2)")).toBeUndefined();
    expect(parseColor("color(srgb 1 0.5 0)")).toEqual([255, 127.5, 0]);
    expect(parseColor("color(display-p3 1 0.5 0)")).toBeUndefined();
    expect(parseColor("#fff")).toEqual([255, 255, 255]);
    expect(parseColor("transparent")).toBeUndefined();
    expect([textOn("#ffee99"), textOn("#003366")]).toEqual(["#111111", "#ffffff"]);
  });
});
