import { expect, it } from "vitest";
import { renderPost } from "./core.ts";
import { injectPagesStyles } from "./lazy/pages-dom.ts";
import { injectStyles } from "./styles.ts";
import { templateAttachment } from "./test/fixtures.ts";
import { options } from "./test/setup.ts";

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

it("a part's letter comes from its heading: a screen reader in Safari would read a counter's", () => {
  const parts = (n: number) => Array.from({ length: n }, (_, i) => ({ name: `s${i}`, block: "text", label: `Part ${i}`, value: "" }));
  const box = document.createElement("div");
  renderPost(
    box,
    [28, 2].map((n, i) => templateAttachment({ template: "t", slots: parts(n) }, i)),
    options(),
  );
  const letters = (name: string) => [...box.querySelectorAll<HTMLElement>(".cz-slot > h3")].map((el) => el.dataset[name]);
  expect(letters("letter").slice(24)).toEqual(["Y", "Z", "AA", "AB", "A", "B"]);
  expect(letters("postLetter").slice(24)).toEqual(["Y", "Z", "AA", "AB", "AC", "AD"]);
  expect(document.getElementById("cz-viewer-styles")?.textContent).not.toContain("counter(");
});
