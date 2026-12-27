import { describe, expect, it } from "vitest";
import { formatBaseline, KB, parseBaseline } from "../src/baseline.ts";
import { checkBudgets, overBudget } from "../src/budgets.ts";
import type { FileSize, Measurement } from "../src/measure.ts";
import { BUDGETS } from "./fixtures.ts";

const file = (key: string, group: FileSize["group"], brotli: number): FileSize => ({
  key,
  file: key,
  group,
  raw: group === "font" ? brotli : brotli * 4,
  gzip: brotli + 1,
  brotli,
});

function measurement(files: FileSize[], fonts: string[] = []): Measurement {
  const of = (g: string, ext: string) => files.filter((f) => f.group === g && f.key.endsWith(ext)).map((f) => f.key);
  return { files, pages: { "index.html": { scripts: of("initial", ".js"), styles: of("initial", ".css"), fonts } } };
}

const app = [file("assets/index.js", "initial", 60 * KB), file("assets/index.css", "initial", 4 * KB)];

describe("checkBudgets", () => {
  it("passes a build within every budget", () => {
    const r = checkBudgets(measurement([...app, file("assets/Thread.js", "chunk", 13 * KB)]), BUDGETS, new Map());
    expect(r.failures).toEqual([]);
    expect(r.subjects.map((s) => s.key)).toEqual(["total:initial-js", "total:initial-css", "assets/Thread.js"]);
  });

  it("adds up every script before the library shows", () => {
    const m = measurement([...app, file("assets/vendor.js", "initial", 41 * KB)]);
    expect(checkBudgets(m, BUDGETS, new Map()).failures).toEqual(["total:initial-js is 101.0 KB, over its 100.0 KB budget."]);
  });

  it("fails CSS, later chunks and viewer files over budget", () => {
    const m = measurement([
      file("assets/index.js", "initial", KB),
      file("assets/index.css", "initial", 21 * KB),
      file("assets/chart.js", "chunk", 51 * KB),
      file("viewer/viewer.js", "viewer", 50 * KB),
    ]);
    expect(checkBudgets(m, BUDGETS, new Map()).failures).toEqual([
      "total:initial-css is 21.0 KB, over its 20.0 KB budget.",
      "assets/chart.js is 51.0 KB, over its 50.0 KB budget.",
    ]);
  });

  it("lets a baseline entry stay over budget up to its size, never above", () => {
    const m = measurement([...app, file("assets/chart.js", "chunk", 218.5 * KB)]);
    const within = checkBudgets(m, BUDGETS, parseBaseline("assets/chart.js 219\n"));
    expect(within.failures).toEqual([]);
    expect(within.known).toEqual([{ key: "assets/chart.js", size: 218.5 * KB, allowed: 219 * KB }]);
    const above = checkBudgets(m, BUDGETS, parseBaseline("assets/chart.js 218\n"));
    expect(above.failures).toEqual(["assets/chart.js is 218.5 KB: over its 50.0 KB budget and above the 218 KB the baseline allows."]);
  });

  it("says which baseline lines can shrink", () => {
    const m = measurement([...app, file("assets/chart.js", "chunk", 100 * KB), file("assets/katex.js", "chunk", 40 * KB)]);
    const r = checkBudgets(m, BUDGETS, parseBaseline("assets/chart.js 219\nassets/katex.js 62\nassets/gone.js 70\n"));
    expect(r.failures).toEqual([]);
    expect(r.stale).toEqual([
      "assets/chart.js shrank: lower its line to 100",
      "assets/katex.js is within budget now: drop its line",
      "assets/gone.js no longer exists: drop its line",
    ]);
  });

  it("checks public pages that are listed and built", () => {
    const m = measurement(app);
    m.files.push(file("assets/public.js", "chunk", 31 * KB));
    m.pages["p.html"] = { scripts: ["assets/public.js"], styles: [], fonts: [] };
    const budgets = { ...BUDGETS, web: { ...BUDGETS.web, publicPages: ["p.html", "s.html"] } };
    expect(checkBudgets(m, budgets, new Map()).failures).toEqual(["total:public-js:p.html is 31.0 KB, over its 30.0 KB budget."]);
  });

  it("allows one preloaded WOFF2 font up to 35 KB", () => {
    const ok = measurement([...app, file("assets/inter.woff2", "font", 30 * KB)], ["assets/inter.woff2"]);
    expect(checkBudgets(ok, BUDGETS, new Map()).failures).toEqual([]);
    const fonts = [file("assets/a.woff2", "font", 36 * KB), file("assets/b.ttf", "font", 10 * KB)];
    const bad = measurement([...app, ...fonts], ["assets/a.woff2", "assets/b.ttf"]);
    expect(checkBudgets(bad, BUDGETS, new Map()).failures).toEqual([
      "2 fonts are preloaded; the budget is 1. Load the rest on use.",
      "preloaded font assets/b.ttf is not WOFF2.",
      "font:assets/a.woff2 is 36.0 KB, over its 35.0 KB budget.",
    ]);
  });
});

describe("baseline", () => {
  it("writes what is over budget, rounded up to a KB, and reads it back", () => {
    const m = measurement([...app, file("viewer/viewer-chart.js", "viewer", 242.1 * KB), file("assets/chart.js", "chunk", 218 * KB)]);
    const text = formatBaseline(overBudget(checkBudgets(m, BUDGETS, new Map())));
    expect(text).toMatch(/^# /);
    expect(parseBaseline(text)).toEqual(
      new Map([
        ["assets/chart.js", 218],
        ["viewer/viewer-chart.js", 243],
      ]),
    );
  });

  it.each(["assets/a.js\n", "assets/a.js big\n", "a b 3\n", "a 0\n", "a 1.5\n"])("rejects %j", (bad) => {
    expect(() => parseBaseline(bad)).toThrow(/line 1/);
  });
});

it("checks the lazy drawing editor against the same chunk budget", () => {
  const b = { ...BUDGETS, web: { ...BUDGETS.web, namedChunksKB: { drawing: 300 } } };
  const result = checkBudgets(
    measurement([file("assets/drawing.js", "chunk", 299 * KB), file("assets/drawingOther.js", "chunk", 51 * KB)]),
    b,
    new Map(),
  );
  expect(result.failures).toEqual([
    "assets/drawing.js is 299.0 KB, over its 50.0 KB budget.",
    "assets/drawingOther.js is 51.0 KB, over its 50.0 KB budget.",
  ]);
});
