import { describe, expect, it } from "vitest";
import { KB } from "../src/baseline.ts";
import { checkBudgets } from "../src/budgets.ts";
import { compareFiles } from "../src/compare.ts";
import type { Measurement } from "../src/measure.ts";
import { checkPhone } from "../src/phone.ts";
import { MARKER, markdown } from "../src/report.ts";
import { BUDGETS } from "./fixtures.ts";

const build = (index: number, chart: number): Measurement => ({
  files: [
    { key: "assets/index.js", file: "assets/index-a.js", group: "initial", raw: 4 * index, gzip: index + 100, brotli: index },
    { key: "assets/chart.js", file: "assets/chart-b.js", group: "chunk", raw: 4 * chart, gzip: chart + 100, brotli: chart },
  ],
  pages: { "index.html": { scripts: ["assets/index.js"], styles: [], fonts: [] } },
});

describe("markdown", () => {
  it("shows budgets, group totals and every file before and after", () => {
    const base = build(60 * KB, 218 * KB);
    const head = build(70 * KB, 210 * KB);
    const budgets = checkBudgets(head, BUDGETS, new Map([["assets/chart.js", 219]]));
    const text = markdown({ head, rows: compareFiles(base, head), budgets, failures: ["initial files grew"], reason: undefined });
    expect(text.startsWith(MARKER)).toBe(true);
    expect(text).toContain("❌ The size check failed:\n\n- initial files grew");
    expect(text).toContain("| total:initial-js | 70.0 KB | 100.0 KB |");
    expect(text).toContain("| 1 files over budget from before the check | listed in `client/size-baseline.txt` | |");
    expect(text).toContain("| initial | 60.0 KB | 70.0 KB | +10.0 KB |");
    expect(text).toContain("| chunk | 218.0 KB | 210.0 KB | −8.0 KB |");
    expect(text).toContain("| `assets/index.js` | initial | 60.0 KB | 70.0 KB | +10.0 KB | 70.1 KB |");
    expect(text).toContain("`client/size-baseline.txt` can shrink");
  });

  it("shows a change under a tenth of a KB in bytes", () => {
    const head = build(60 * KB - 12, 10 * KB);
    const text = markdown({
      head,
      rows: compareFiles(build(60 * KB, 10 * KB), head),
      budgets: checkBudgets(head, BUDGETS, new Map()),
      failures: [],
      reason: undefined,
    });
    expect(text).toContain("| initial | 60.0 KB | 60.0 KB | −12 B |");
  });

  it("says when there is nothing to compare with, and quotes the growth reason", () => {
    const head = build(60 * KB, 10 * KB);
    const text = markdown({ head, rows: [], budgets: checkBudgets(head, BUDGETS, new Map()), failures: [], reason: "worth it" });
    expect(text).toContain("✅ Within budget, no unexplained growth.");
    expect(text).toContain("Growth explained in the PR: _worth it_");
    expect(text).toContain("_No build of main to compare with: sizes only._");
    expect(text).toContain("| `assets/chart.js` | chunk | – | 10.0 KB | – | 10.1 KB |");
  });
});

describe("checkPhone", () => {
  const MB = 1024 * 1024;

  it("passes today's build: a 1.44 MB Hermes bundle in a 12.06 MB APK", () => {
    const r = checkPhone({ bundle: 1_508_944, apk: 12_647_919 }, BUDGETS);
    expect(r.failures).toEqual([]);
    expect(r.lines).toEqual(["JS bundle (Hermes bytecode): 1.44 MB (budget 3.00 MB)", "APK: 12.06 MB (budget 25.00 MB)"]);
  });

  it("fails each size over its budget", () => {
    const r = checkPhone({ bundle: 3 * MB + 1, apk: 26 * MB }, BUDGETS);
    expect(r.failures).toEqual([
      "JS bundle (Hermes bytecode) is 3.00 MB, over its 3.00 MB budget.",
      "APK is 26.00 MB, over its 25.00 MB budget.",
    ]);
  });
});
