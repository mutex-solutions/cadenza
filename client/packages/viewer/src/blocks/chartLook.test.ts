// The real Vega, with the kinds of charts that take their colors from settings of their own.
import embed, { type VisualizationSpec } from "vega-embed";
import { describe, expect, it } from "vitest";
import { LOOKS, putOn } from "../test/looks.ts";
import { contrast, parseColor } from "../theme-colors.ts";
import { renderChart } from "../lazy/chart.ts";
import { themedConfig } from "./chartLook.ts";

const values = ["a", "b", "c", "d"].flatMap((k, i) => [1, 2, 3, 4].map((n) => ({ k, day: `d${n}`, n: n * (i + 1) })));
const x = { field: "day", type: "nominal" };
const y = { field: "n", type: "quantitative" };
const byName = { x: { field: "k", type: "nominal" }, y };

const CHARTS: Record<string, object> = {
  "words and a rule": {
    encoding: byName,
    layer: [
      { mark: "text", encoding: { text: y } },
      { mark: "rule", encoding: { x: null, y: { datum: 5 } } },
    ],
  },
  "a box plot": { mark: "boxplot", encoding: byName },
  "error bars": { mark: "errorbar", encoding: byName },
  "small charts side by side": { mark: "bar", encoding: { x, y, column: { field: "k", type: "nominal" } } },
};

/** Vega's own colors are partly names. */
const NAMED: Record<string, string> = { black: "#000000", white: "#ffffff" };

/** Draws a chart in a look and gives the colors of its words and of its marks. */
async function colorsOf(look: (typeof LOOKS)[number], spec: object): Promise<{ words: string[]; marks: string[] }> {
  const { el, done } = putOn(look);
  const whole = { width: 300, data: { values }, ...spec } as VisualizationSpec;
  const { finalize } = await embed(el, whole, { ast: true, actions: false, renderer: "svg", config: themedConfig(el) });
  const found = { words: new Set<string>(), marks: new Set<string>() };
  for (const shape of el.querySelectorAll("svg text, svg .mark-rule line, svg path")) {
    // Its axes are quiet on purpose, and what is see-through has no color.
    if (shape.localName !== "text" && shape.closest(".role-axis-grid, .role-axis-domain, .role-axis-tick, .role-legend, .background"))
      continue;
    for (const name of ["fill", "stroke"]) {
      const drawn = shape.getAttribute(name) ?? "";
      const color = parseColor(NAMED[drawn] ?? drawn);
      const hex = color && `#${color.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`;
      if (hex) found[shape.localName === "text" ? "words" : "marks"].add(hex);
    }
  }
  finalize();
  done();
  return { words: [...found.words], marks: [...found.marks] };
}

describe("a chart in the reader's theme", () => {
  it.each(["row", "column"])("keeps full category labels apart in each %s", async (channel) => {
    const { el, done } = putOn(LOOKS.find((l) => l.dark)!);
    const stop = new AbortController();
    const root = document.documentElement.style;
    const before = root.fontSize;
    try {
      root.fontSize = "34px";
      Object.defineProperty(el, "clientWidth", { value: 900 });
      const days = ["Wednesday", "Thursday", "Saturday"];
      const data = { values: values.map((v) => ({ ...v, day: days[v.n % days.length] })) };
      const spec = { data, mark: "bar", encoding: { x, y, [channel]: byName.x } };
      await renderChart(el, spec, () => themedConfig(el, spec), stop.signal);
      expect(el.querySelector(".cell > g > path.background")?.getAttribute("d")).toContain("v110");
      const labels = [...el.querySelectorAll(".role-axis-label text")].filter((t) => days.includes(t.textContent ?? ""));
      expect(new Set(labels.map((t) => t.textContent))).toEqual(new Set(days));
      for (const label of labels) expect(label.getAttribute("transform")).toMatch(/rotate\((-90|270)\)/);
    } finally {
      root.fontSize = before;
      stop.abort();
      done();
    }
  });

  it.each(LOOKS)("can be read in $name, whatever it is made of", async (look) => {
    const faint: string[] = [];
    for (const [name, spec] of Object.entries(CHARTS)) {
      const { words, marks } = await colorsOf(look, spec);
      expect(words.length, name).toBeGreaterThan(0);
      expect(marks.length, name).toBeGreaterThan(0);
      const { bg } = look.vars;
      faint.push(...words.filter((c) => contrast(c, bg) < 4.45).map((c) => `${name}: words ${c}`));
      // The middle of a box is a gap in the page's color.
      faint.push(...marks.filter((c) => c !== bg.toLowerCase() && contrast(c, bg) < 2.95).map((c) => `${name}: ${c}`));
    }
    expect(faint).toEqual([]);
  });

  it("keeps the colors a chart sets itself", async () => {
    const own = { mark: { type: "rule", color: "#123456" }, encoding: { ...byName, y: { ...y, scale: { domain: [0, 20] } } } };
    const heat = {
      mark: "rect",
      encoding: { x, color: { field: "k", type: "ordinal", scale: { range: ["#010203", "#040506", "#070809", "#0a0b0c"] } } },
    };
    expect((await colorsOf(LOOKS[0]!, own)).marks).toContain("#123456");
    expect((await colorsOf(LOOKS[0]!, heat)).marks).toEqual(expect.arrayContaining(["#010203", "#0a0b0c"]));
  });
});
