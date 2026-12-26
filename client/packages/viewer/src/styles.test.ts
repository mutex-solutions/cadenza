import { expect, it } from "vitest";
import { injectPagesStyles } from "./lazy/pages-dom.ts";
import { injectStyles } from "./styles.ts";

it("every text grows with the reader's text size: a size is in --_u, em or rem, not in px", () => {
  injectStyles(document);
  injectPagesStyles(document);
  const css = [...document.querySelectorAll("style")].map((s) => s.textContent).join("");
  const sizes = [...css.matchAll(/([^{}]*)\{([^{}]*)\}/g)].flatMap(([, where = "", rules = ""]) =>
    [...rules.matchAll(/(?:^|;)(?:font|font-size|line-height):([^;]*)/g)].map((m) => `${where.trim()} ${m[1]}`),
  );
  expect(sizes.length).toBeGreaterThan(30);
  // The comment button's box has one size, so its words do too.
  expect(sizes.filter((s) => /\dpx/.test(s) && !s.startsWith(".cz-comment"))).toEqual([]);
  expect(css).toContain(".cz-root{--_u:var(--cz-u,max(1px,.0625rem));");
});

it("the line numbers of a changed line are as strong as tokens' readability test takes them", () => {
  injectStyles(document);
  expect(document.getElementById("cz-viewer-styles")?.textContent).toContain("color-mix(in srgb,var(--_muted) 30%,var(--_text))");
});
