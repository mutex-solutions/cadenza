// The real Vega, with charts that make rows of their own.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import file from "../../../../../internal/template/testdata/chart-rows.json";
import { MAX_MADE_ROWS } from "./chart-rows.ts";
import { renderChart } from "./chart.ts";

const VEGA = "https://vega.github.io/schema/vega/v6.json";

// Vega logs what stops a chart.
beforeEach(() => void vi.spyOn(console, "error").mockImplementation(() => undefined));
afterEach(() => void vi.restoreAllMocks());

async function draws(spec: unknown): Promise<boolean> {
  const el = document.createElement("div");
  document.body.append(el);
  try {
    await renderChart(el, spec);
    return true;
  } catch (e) {
    expect(String(e)).toContain("too many rows");
    return false;
  } finally {
    el.remove();
  }
}

/** A Vega chart that puts its rows through some transforms. */
const through = (values: unknown[], transform: unknown[]) => ({ $schema: VEGA, marks: [], data: [{ name: "rows", values, transform }] });
const rows = (n: number) => Array.from({ length: n }, (_, i) => ({ i, k: `k${i}`, list: Array.from({ length: 50 }, (_, j) => j) }));

it("has the limit the server names, and draws the charts the server finds nothing wrong with", async () => {
  expect(MAX_MADE_ROWS).toBe(file.most);
  const wrong: string[] = [];
  for (const c of file.charts) if ((await draws(c.spec)) !== !("mistake" in c)) wrong.push(c.name);
  expect(wrong).toEqual([]);
}, 60_000);

it.each<[string, unknown[], number, number]>([
  ["cross", [{ type: "cross" }], 100, 317],
  ["cross twice", [{ type: "cross" }, { type: "cross" }], 10, 18],
  ["aggregate with every combination", [{ type: "aggregate", groupby: ["i", "k"], cross: true }], 100, 317],
  ["fold after fold", Array(4).fill({ type: "fold", fields: ["i", "k", "list"] }), 10, 1000],
  [
    "flatten after flatten",
    [
      { type: "flatten", fields: ["list"], as: ["a"] },
      { type: "flatten", fields: ["list"], as: ["b"] },
    ],
    10,
    40,
  ],
  ["impute", [{ type: "impute", field: "i", key: "i", groupby: ["k"], value: 0 }], 100, 317],
  ["quantile for each group", [{ type: "quantile", field: "i", groupby: ["k"], step: 0.01 }], 10, 1001],
  ["kde for each group", [{ type: "kde", field: "i", groupby: ["k"], extent: [0, 1], steps: 100 }], 10, 1000],
])("%s: draws few rows, and stops at many", async (_, transform, few, many) => {
  expect(await draws(through(rows(few), transform))).toBe(true);
  expect(await draws(through(rows(many), transform))).toBe(false);
});

const x = { field: "k", type: "nominal" };
const y = { field: "i", type: "quantitative" };

it.each<[string, object]>([
  ["a line with points", { mark: { type: "line", point: true }, encoding: { x, y } }],
  ["bars with their numbers", { encoding: { x, y }, layer: [{ mark: "bar" }, { mark: "text", encoding: { text: y } }] }],
  ["a box plot", { mark: "boxplot", encoding: { x, y } }],
])("draws %s, whose scale reads the rows of several parts", async (_, spec) => {
  const el = document.createElement("div");
  await renderChart(el, { width: 300, data: { values: rows(5) }, ...spec });
  expect(console.error).not.toHaveBeenCalled();
  expect(el.querySelectorAll(".role-mark").length).toBeGreaterThan(0);
});

it("counts the rows of several sources together", async () => {
  const from = (n: number) => ({
    $schema: VEGA,
    marks: [],
    data: [
      { name: "a", values: rows(n) },
      { name: "b", values: rows(2 * n).slice(n) },
      { name: "both", source: ["a", "b"], transform: [{ type: "aggregate", groupby: ["i", "k"], cross: true }] },
    ],
  });
  expect(await draws(from(50))).toBe(true);
  expect(await draws(from(159))).toBe(false);
});

it("counts what expressions, distributions and axes make", async () => {
  const signal = (update: string) => ({ $schema: VEGA, marks: [], signals: [{ name: "s", update }] });
  expect(await draws(signal("sequence(1000)"))).toBe(true);
  expect(await draws(signal("length(sequence(0, 10, 2)) == 5 ? 1 : sequence(1e8)"))).toBe(true);
  // One that is made while Vega reads the chart stops it right there.
  expect(await draws(signal("sequence(0, 200000)"))).toBe(false);
  const density = (steps: number) => through([], [{ type: "density", extent: [0, 1], steps, distribution: { function: "normal" } }]);
  expect(await draws(density(100))).toBe(true);
  expect(await draws(density(200_000))).toBe(false);
  const ofNothing = { type: "kde", field: "i", extent: [0, 1], steps: 200_000 };
  expect(await draws(through([], [ofNothing]))).toBe(false);
  const axis = (tickCount: number) => ({
    $schema: VEGA,
    width: 100,
    scales: [{ name: "x", type: "linear", range: "width", domain: [0, 1] }],
    axes: [{ scale: "x", orient: "bottom", tickCount }],
  });
  expect(await draws(axis(5))).toBe(true);
  expect(await draws(axis(200_000))).toBe(false);
});

it("counts each run anew, so a chart that changes goes on", async () => {
  const spec = {
    $schema: VEGA,
    marks: [],
    signals: [{ name: "n", value: 1 }],
    data: [{ name: "rows", transform: [{ type: "sequence", start: 0, stop: { signal: "60000 + n" } }] }],
  };
  const { default: embed } = await import("vega-embed");
  const { view } = await embed(document.createElement("div"), spec as never, { actions: false });
  for (const n of [2, 3]) await view.signal("n", n).runAsync();
  expect(view.data("rows")).toHaveLength(60_003);
  view.finalize();
});
