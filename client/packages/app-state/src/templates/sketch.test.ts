import { describe, expect, it } from "vitest";
import { blockOf, cardsOf, changeOf, diffLines, ownValues, partsOfEntry, said, SAMPLES } from "./sketch.ts";

const style = "<style>body{font:14px system-ui;overflow-wrap:anywhere}section{margin:0 0 1em;white-space:pre-wrap}</style>";
const template = (html?: string, source = "builtin") => partsOfEntry({ kind: "template", name: "weekly", source, html });

describe("the parts of a card's picture", () => {
  it("reads the headings and values the server sends with a template, without a DOM", () => {
    const html = `${style}<section><b>Why &amp; when</b><br>It is &lt;b&gt; &#34;fast&#34;,\nand it&#39;s **calm**</section><section><b>metrics</b><br>[{&#34;label&#34;:&#34;p95&#34;,&#34;value&#34;:12}]</section>`;
    expect(template(html)).toEqual([
      { label: "Why & when", value: 'It is <b> "fast",\nand it\'s **calm**' },
      { block: "metrics", value: [{ label: "p95", value: 12 }] },
    ]);
  });
  it("reads an escaped sign once: the words &amp;lt; stay the words &lt;", () => {
    expect(template("<section><b>A b</b><br>&amp;lt;</section>")).toEqual([{ label: "A b", value: "&lt;" }]);
  });
  it("finds no parts in a drawn page, in nothing, or in a source's own block", () => {
    expect(template("<b>Sample</b>")).toEqual([]);
    expect(template("<section><b>A</b><br><i>x</i></section>")).toEqual([]);
    expect(template(undefined)).toEqual([]);
    expect(partsOfEntry({ kind: "block", name: "week-card", source: "agent", html: "<section><b>A</b><br>x</section>" })).toEqual([]);
  });
  it("fills every built-in block with a sample of its own shape", () => {
    for (const name of Object.keys(SAMPLES)) {
      const [part] = partsOfEntry({ kind: "block", name, source: "builtin" });
      expect(part && blockOf(part)).toBe(name);
    }
  });
});

describe("the values of a picture", () => {
  it("writes numbers as a reader does", () => {
    expect([12840, 1.2, -1234567.8912, 0, 999, true, null, {}].map(said)).toEqual([
      "12,840",
      "1.2",
      "-1,234,567.891",
      "0",
      "999",
      "true",
      "",
      "",
    ]);
  });
  it("says how far a number moved and whether that is good", () => {
    expect(changeOf({ value: 1.2, before: 1.9, good: "down" })).toEqual({ change: "−37%", tone: "good" });
    expect(changeOf({ value: 90, before: 100, good: "up" })).toEqual({ change: "−10%", tone: "bad" });
    expect(changeOf({ value: 110, before: 100 })).toEqual({ change: "+10%", tone: "" });
    expect(changeOf({ value: 5 })).toEqual({ change: "", tone: "" });
  });
  it("puts the title of somebody's own block first, then its lists, then the rest", () => {
    const rows = [{ n: 1 }];
    expect(ownValues({ count: 3, title: "Week", rows, none: null })).toEqual([
      { value: "Week", title: true },
      { value: rows, title: false },
      { value: 3, title: false },
    ]);
  });
  it("shows named numbers as cards and other rows as a table", () => {
    expect(cardsOf([{ name: "Orders", now: 412, by: "+8%" }]).cards).toEqual([{ name: "Orders", value: "412", change: "+8%" }]);
    expect(cardsOf([{ a: "x", b: "y" }])).toEqual({ cells: [["x", "y"]] });
  });
  it("leaves out the lines of a change that only say where", () => {
    expect(diffLines("--- a\n+++ b\n@@ -1 +1 @@\n-old\n+new\n same")).toEqual(["-old", "+new", " same"]);
  });
});

it("shows a number with many digits as it was written, also on a card's picture", () => {
  const html = `${style}<section><b>table</b><br>{"columns":["Id"],"rows":[[12345678901234567890]]}</section>`;
  const [part] = template(html);
  const { rows } = part!.value as { rows: unknown[][] };
  expect(said(rows[0]![0])).toBe("12345678901234567890");
});

it.each([
  ["500,00 €", "1.000,00 €", "−50%"],
  ["007", "006", ""],
  ["09:30", "10:00", ""],
  ["2024-01-02", "2025-06-01", ""],
  ["1 MB", "500 KB", ""],
])("a card's picture says of %s after %s: %j", (value, before, change) => {
  expect(changeOf({ value, before }).change).toBe(change);
});
