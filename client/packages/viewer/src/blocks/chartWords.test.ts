import { afterEach, expect, it, vi } from "vitest";
import { renderPost, setLazyLoaders } from "../core.ts";
import { slotAttachment } from "../test/fixtures.ts";
import { ctx, flush, installIO, options } from "../test/setup.ts";
import { chartWords } from "./chartWords.ts";

afterEach(() => vi.restoreAllMocks());

const x = { field: "k", type: "nominal" };
const y = { field: "n", type: "quantitative" };
const values = [
  { k: "DE", n: 412 },
  { k: "FR", n: 1200 },
];
const chart = { mark: "bar", data: { values }, encoding: { x, y } };

/** Every table as lines: its caption, then its rows. */
function said(spec: unknown, label = "Sales") {
  const { words, whole } = chartWords(ctx(), spec, label);
  const tables = [...words.querySelectorAll("table")].map((t) => [
    t.caption!.textContent,
    ...[...t.rows].map((row) => [...row.cells].map((c) => c.textContent).join(" | ")),
  ]);
  return { tables, whole, text: [...words.querySelectorAll("p")].map((p) => p.textContent) };
}

it("says the title and the kind, then the values with the names first", () => {
  expect(said({ ...chart, title: "Orders by country" })).toEqual({
    tables: [["Orders by country, bar chart", "k | n", "DE | 412", "FR | 1,200"]],
    whole: true,
    text: [],
  });
  const lying = { ...chart, encoding: { x: { ...y, title: "Orders" }, y: { ...x, axis: { title: "Country" } } } };
  expect(said(lying).tables[0]).toEqual(["Sales, bar chart", "Country | Orders", "DE | 412", "FR | 1,200"]);
  const { words } = chartWords(ctx(), chart, "Sales");
  expect([...words.querySelectorAll("th")].map((th) => th.scope)).toEqual(["col", "col", "row", "row"]);
  expect(words.querySelector("caption span")!.getAttribute("lang")).toBe("en");
});

it.each([
  ["line", "line chart"],
  [{ type: "line", point: true }, "line chart"],
  ["point", "point chart"],
  ["area", "area chart"],
  ["arc", "pie chart"],
  ["rect", "heat map"],
  ["boxplot", "box plot"],
  ["tick", "chart"],
  [undefined, "chart"],
])("calls the mark %j a %s", (mark, kind) => {
  expect(said({ ...chart, mark }).tables[0]![0]).toBe(`Sales, ${kind}`);
});

it("names the kinds that are drawn over one another, without their labels and points", () => {
  const layer = [{ mark: "bar" }, { mark: "text" }, { mark: "line" }, { mark: "point" }, { data: { values: [{}] }, mark: "rule" }];
  const { tables } = said({ ...chart, mark: undefined, layer });
  expect(tables.map((t) => t[0])).toEqual(["Sales, bar chart and line chart"]);
});

it("gives each chart that stands beside another its own table and title", () => {
  const both = {
    title: "Both",
    hconcat: [
      { ...chart, title: { text: ["First", "half"] } },
      { ...chart, mark: "line" },
    ],
  };
  expect(said(both).tables.map((t) => t[0])).toEqual(["First half, bar chart", "Both, line chart"]);
});

it("says the first 50 rows of a large chart and how many there are", () => {
  const many = Array.from({ length: 1234 }, (_, n) => ({ k: `K${n}`, n }));
  const [caption, , ...rows] = said({ ...chart, data: { values: many } }).tables[0]!;
  expect(caption).toBe("Sales, bar chart, first 50 of 1,234 rows");
  expect(rows).toHaveLength(50);
  expect(rows.at(-1)).toBe("K49 | 49");
  const wide = [Object.fromEntries(Array.from({ length: 40 }, (_, i) => [`c${i}`, i]))];
  expect(said({ ...chart, data: { values: wide } }).tables[0]![0]).toBe("Sales, bar chart, first 30 of 40 columns");
});

it("reads data that is text, a named set, or a list of plain values", () => {
  const csv = { values: 'k,n\n"DE, all",412\n', format: { type: "csv" } };
  expect(said({ ...chart, data: csv }).tables[0]!.slice(1)).toEqual(["k | n", "DE, all | 412"]);
  expect(said({ ...chart, data: { values: JSON.stringify(values) } }).tables[0]).toHaveLength(4);
  expect(said({ ...chart, datasets: { a: values }, data: { name: "a" } }).tables[0]).toHaveLength(4);
  expect(said({ ...chart, data: { values: [3, 4] } }).tables[0]!.slice(1)).toEqual(["data", "3", "4"]);
  expect(said({ ...chart, data: { values: [null, "a"] } }).tables[0]!.slice(1)).toEqual(["data", "", "a"]);
});

it("keeps the first row when the chart gives the column names separately", () => {
  for (const type of ["csv", "dsv"]) {
    const data = { values: "DE,412\nFR,912", format: { type, header: ["k", "n"] } };
    expect(said({ ...chart, data }).tables[0]!.slice(1)).toEqual(["k | n", "DE | 412", "FR | 912"]);
  }
});

it("says a year as a year, and an empty or missing value as nothing", () => {
  const rows = [{ k: 2026, n: null }, { n: 5 }];
  expect(said({ ...chart, data: { values: rows } }).tables[0]!.slice(2)).toEqual(["2026 | ", " | 5"]);
});

it("doesn't give the values the title of what is counted from them", () => {
  const mean = { ...chart, encoding: { x, y: { ...y, aggregate: "mean", title: "Mean" } } };
  expect(said(mean).tables[0]![1]).toBe("k | n");
});

it("keeps the picture for everybody where the values aren't in the chart", () => {
  for (const data of [{ sequence: { start: 0, stop: 5 } }, { values: [] }, { values: "{" }, undefined])
    expect(said({ ...chart, data })).toEqual({ tables: [], whole: false, text: ["Sales, bar chart"] });
  expect(said({ hconcat: Array(11).fill(chart) }).whole).toBe(false);
  expect(said("x", "").text).toEqual(["chart"]);
});

it("says what the author says of the chart, and survives one that is deep in itself", () => {
  expect(said({ ...chart, description: "Germany leads" }).text).toEqual(["Germany leads"]);
  let deep: object = chart;
  for (let i = 0; i < 20_000; i++) deep = { layer: [deep] };
  expect(said(deep).whole).toBe(false);
});

it("sets the values as text", () => {
  const { words } = chartWords(ctx(), { ...chart, title: "<b>t</b>", data: { values: [{ k: "<img src=x>", n: 1 }] } }, "");
  expect(words.querySelector("img, b")).toBeNull();
});

it("a chart's picture and source are kept from a screen reader only where the table says it all", async () => {
  installIO();
  const seen: (string | undefined)[] = [];
  setLazyLoaders({
    chart: async () => ({ renderChart: async (el: HTMLElement) => void seen.push(el.dataset.said) }),
    diagram: () => Promise.reject(new Error()),
  });
  const box = document.createElement("div");
  const made = { ...chart, data: { sequence: { start: 0, stop: 5 } } };
  renderPost(box, [slotAttachment("chart", chart), slotAttachment("chart", made)], options());
  const sources = () => [...box.querySelectorAll("pre")].map((pre) => pre.getAttribute("aria-hidden"));
  expect(sources()).toEqual(["true", null]);
  await flush();
  await flush();
  expect(seen).toEqual(["", undefined]);
  expect(box.querySelectorAll(".cz-chart-words table")).toHaveLength(1);
  expect(box.querySelector(".cz-chart-words table")!.closest("[tabindex], .cz-md-scroll")).toBeNull();
});

it("a chart that can't be drawn shows its source to everybody", async () => {
  installIO();
  const none = () => Promise.reject(new Error());
  setLazyLoaders({ chart: none, diagram: none });
  const box = document.createElement("div");
  renderPost(box, [slotAttachment("chart", chart)], options());
  await flush();
  await flush();
  expect(box.querySelector(".cz-note")!.textContent).toContain("Couldn't draw the chart");
  expect(box.querySelector("pre")!.hasAttribute("aria-hidden")).toBe(false);
});
