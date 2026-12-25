import { describe, expect, it } from "vitest";
import { fallbackCss, fallbackFamilies } from "./fallbacks.ts";
import { FONT_PAIRS } from "./fonts.ts";
import { STYLES } from "./styles.ts";

const css = fallbackCss();
const rules = css.split("\n");

describe("stand-ins while a web font loads", () => {
  it("follow the web font in every font list, before the device's own choice", () => {
    const lists = [...FONT_PAIRS.flatMap((p) => [p.mono, p.prose]), ...STYLES.flatMap(({ fonts }) => [fonts.sans, fonts.ital, fonts.mono])];
    for (const list of lists) {
      const names = list.split(", ");
      const first = names.findIndex((n) => n.includes(" Fallback"));
      expect(first, list).toBeGreaterThan(0);
      expect(names.slice(0, first).join(), list).not.toMatch(/system-ui|monospace|serif/);
      for (const name of names.filter((n) => n.includes(" Fallback"))) expect(css).toContain(`font-family:${name};`);
    }
  });

  it("are stretched to the web font's width, with its height undone from the stretch", () => {
    expect(fallbackFamilies("Geist")).toBe('"Geist Fallback", "Geist Fallback 2"');
    const arial = rules.find((r) => r.includes('"Geist Fallback";font-weight:100 599'));
    expect(arial).toContain('local("Arial")');
    expect(arial).toContain("size-adjust:102.7%;ascent-override:97.86%;descent-override:28.73%;line-gap-override:0%;");
    const consolas = rules.find((r) => r.includes('"Geist Mono Fallback 2";font-weight:100 599'));
    expect(consolas).toContain('src:local("Consolas");size-adjust:109.13%;');
  });

  it("leave scripts the web fonts don't have to the device", () => {
    for (const rule of rules) expect(rule).toContain("unicode-range:U+0-2FF,");
  });
});
