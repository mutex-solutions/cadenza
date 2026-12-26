// What tells a control apart from the page. tokens' readability test holds the colours named here to WCAG AA in every look.
import { describe, expect, it } from "vitest";
import controls from "@cadenza/ui-web/ui.css?inline";

const SHEETS = import.meta.glob<string>("../features/**/*.css", { query: "?inline", import: "default", eager: true });

function sheet(path: string): string {
  const css = Object.entries(SHEETS).find(([p]) => p.endsWith(path))?.[1];
  if (!css) throw new Error(`no stylesheet ${path}`);
  return css;
}
const artifact = sheet("/artifact/artifact.css");
const menus = sheet("/artifact/ui/ui.css");
const sharing = sheet("/sharing/sharing.css");
const sources = sheet("/sources/sources.css");
const library = sheet("/library/library.css");

/** What a rule says, by its selector as written. */
function rule(css: string, selector: string): string {
  const at = `\n${css}`.indexOf(`\n${selector} {`);
  if (at < 0) throw new Error(`no rule ${selector}`);
  return css.slice(at, css.indexOf("}", at));
}

describe("controls", () => {
  it.each([
    ["a field", controls, ".field,\n.select"],
    ["an answer's circle", artifact, ".cz-radio"],
    ["a field in a menu", menus, ".cz-field"],
    ["the people of a share", sharing, ".people-box"],
    ["a server's address", sources, ".src-field"],
  ])("%s has an edge you can see", (_, css, selector) => {
    expect(rule(css, selector)).toMatch(/(border|box-shadow):[^;]*var\(--(edge|muted)\)/);
  });

  it.each([
    ["in settings", controls, ".sw,\n.sw:focus-visible", ".sw::after"],
    ["in a post", artifact, ".cz-switch", ".cz-switch::after"],
  ])("a switch %s can be seen, on and off", (_, css, selector, knob) => {
    expect(rule(css, selector)).toMatch(/background: var\(--edge\)/);
    expect(rule(css, knob)).toMatch(/background: var\(--onPencil\)/);
  });

  it("says who asks in the accent for text", () => {
    expect(rule(artifact, ".cz-ask-who")).toMatch(/[^-]color: var\(--pencilText\)/);
  });

  it("counts in a chip in the second text colour, which passes on every chip", () => {
    expect(rule(library, ".chip .n")).toMatch(/[^-]color: var\(--text2\)/);
  });

  it("draws one ring around the field the keyboard is in", () => {
    expect(rule(controls, ".field:focus,\n.select:focus")).toMatch(/outline: 2px solid transparent/);
  });

  it("shows where the keyboard is in a share link", () => {
    expect(rule(artifact, ".cz-linkrow:has(input:focus)")).toMatch(/box-shadow: 0 0 0 2px var\(--pencil\)/);
  });
});
