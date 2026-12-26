import { describe, expect, it } from "vitest";
import { contrast, mix } from "./color.ts";
import { DEFAULT_STYLE, STYLE_IDS } from "./ids.ts";
import { STYLES, styleById, TEXT_SIZES } from "./styles.ts";
import { styleFailures } from "./test/readability.ts";

describe("styles", () => {
  it("has the six styles, in order, with unique ids", () => {
    expect(STYLES.map((s) => s.id)).toEqual(["graphite", "redpencil", "slate", "studio", "terminal", "soft"]);
    expect(STYLES.map((s) => s.id)).toEqual(STYLE_IDS);
    expect(new Set(STYLES.map((s) => s.name)).size).toBe(STYLES.length);
  });

  it("falls back to Terminal for an unknown or missing id", () => {
    expect(styleById("slate").name).toBe("Slate");
    expect(styleById("nope").id).toBe(DEFAULT_STYLE);
    expect(styleById(null).id).toBe("terminal");
  });

  it("keeps text readable in both modes", () => {
    for (const s of STYLES) {
      for (const c of [s.light, s.dark]) {
        expect(contrast(c.ink, c.bg), `${s.id} ink`).toBeGreaterThanOrEqual(7);
        expect(contrast(c.muted, c.sheet), `${s.id} muted`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(c.pencilText, c.sheet), `${s.id} pencilText`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(mix(c.text2, 0.8, c.ink), c.pencilSoft), `${s.id} quiet text on a selected row`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(c.text2, c.sheet3), `${s.id} text2 on the version tabs`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(c === s.dark ? c.bg : "#FFFFFF", c.pencil), `${s.id} answer`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(mix(c.text2, 0.8, c.ink), c.sheet3), `${s.id} disabled answer`).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  // Terminal's colours are its schemes', which tokens.test.ts checks.
  it.each(STYLES.filter((s) => !s.takesScheme).map((s) => [s.id, s] as const))(
    "%s: text and edges pass on what they sit on",
    (_id, style) => {
      expect(styleFailures(style)).toEqual([]);
    },
  );

  it("lets only Terminal take a colour scheme and font pair", () => {
    expect(STYLES.filter((s) => s.takesScheme).map((s) => s.id)).toEqual(["terminal"]);
  });

  it("swatches start with the light background and end with the dark one", () => {
    for (const s of STYLES) {
      expect(s.swatches[0]).toBe(s.light.bg);
      expect(s.swatches[3]).toBe(s.dark.bg);
    }
  });
});

describe("text sizes", () => {
  it("scales the root font size", () => {
    expect(TEXT_SIZES.map((t) => [t.id, t.scale])).toEqual([
      ["s", 0.875],
      ["m", 1],
      ["l", 1.125],
    ]);
  });
});

describe("style CSS", () => {
  it("gives every style but Terminal its own colours and faces, light and dark", async () => {
    const { themeCss } = await import("./css.ts");
    const css = themeCss();
    expect(css).toContain(':root[data-style="slate"]{--bg:#ECEFF3;');
    expect(css).toContain(':root[data-style="slate"][data-mode="dark"]{--bg:#0D131A;');
    expect(css).toMatch(/:root\[data-style="redpencil"\]\{[^}]*--group-radius:0rem;/);
    expect(css).not.toContain('data-style="terminal"');
  });
});
