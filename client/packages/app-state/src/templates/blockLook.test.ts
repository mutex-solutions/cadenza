import { describe, expect, it } from "vitest";
import { keepsPaper } from "./blockLook.ts";

const css = (rules: string) => `<style>${rules}</style><p>x</p>`;

describe("whether a block keeps the white paper it was made on", () => {
  it.each([
    ["no style at all", "<h2>Week</h2>"],
    ["no colours", css("h1{font-size:2rem;border:1px solid #ccc;background:none;color:inherit !important}")],
    ["a text colour and what is behind it", css(".card{background:#fff;color:#111}")],
    ["both in one attribute", '<p style="color:black;background-color:white">x</p>'],
    ["the theme's variables", css("h1{color:var(--cz-accent)}.warn{color:#c00}")],
    ["the word color in its text", "<p>color: red</p>"],
    [
      "colours in its data and script only",
      '<p>x</p><script type="application/json">{"a":"<p style=\\"color:red\\">"}</script><script>s="color:red"</script>',
    ],
    ["a break in a style", css("p{color:initial;background:transparent no-repeat 0 0/50% auto}")],
  ])("takes the page's look with %s", (_what, html) => expect(keepsPaper(html)).toBe(false));

  it.each([
    ["a text colour alone", css("h1{color:#333}")],
    ["a named one", css("@media print{h1{COLOR: DarkSlateGray}}")],
    ["what is behind alone", css("body{background:linear-gradient(red,blue)}")],
    ["a variable of its own", css(":root{--ink:#222}p{color:var(--ink)}")],
    ["an attribute", "<p style='color:rgb(1,2,3)'>x</p>"],
    ["an old attribute", '<table bgcolor="yellow"><tr><td>x</table>'],
    ["half in a rule inside another", css(".a{background:#fff;color:#111;.b{color:#666}}")],
  ])("keeps it with %s", (_what, html) => expect(keepsPaper(html)).toBe(true));

  it("reads a large hostile page in one go", () => {
    const start = Date.now();
    for (const part of ["<", "<script", "<style", "/*", "{", "var(", '<p style="', "color:", "a".repeat(9)])
      keepsPaper(part.repeat(200_000));
    expect(Date.now() - start).toBeLessThan(3000);
  });
});
