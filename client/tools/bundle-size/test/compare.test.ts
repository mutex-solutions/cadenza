import { describe, expect, it } from "vitest";
import { KB } from "../src/baseline.ts";
import { checkBudgets } from "../src/budgets.ts";
import { compareFiles, groupDeltas, groupTotals, growthFailures, growthReason } from "../src/compare.ts";
import type { FileSize, Measurement } from "../src/measure.ts";
import { markdown } from "../src/report.ts";
import { BUDGETS } from "./fixtures.ts";

const m = (...files: [string, FileSize["group"], number][]): Measurement => ({
  files: files.map(([key, group, brotli]) => ({ key, file: key, group, raw: brotli, gzip: brotli, brotli })),
  pages: {},
});

const base = m(["assets/index.js", "initial", 60 * KB], ["assets/chunk-OLD.js", "chunk", 30 * KB], ["assets/Thread.js", "chunk", 13 * KB]);

describe("compareFiles", () => {
  it("lists every file in either build, largest change first", () => {
    const head = m(
      ["assets/index.js", "initial", 61 * KB],
      ["assets/chunk-NEW.js", "chunk", 31 * KB],
      ["assets/Thread.js", "chunk", 13 * KB],
    );
    expect(compareFiles(base, head)).toEqual([
      { key: "assets/chunk-NEW.js", group: "chunk", baseGroup: "chunk", before: 0, after: 31 * KB, delta: 31 * KB },
      { key: "assets/chunk-OLD.js", group: "chunk", baseGroup: "chunk", before: 30 * KB, after: 0, delta: -30 * KB },
      { key: "assets/index.js", group: "initial", baseGroup: "initial", before: 60 * KB, after: 61 * KB, delta: KB },
      { key: "assets/Thread.js", group: "chunk", baseGroup: "chunk", before: 13 * KB, after: 13 * KB, delta: 0 },
    ]);
  });

  it("totals each group, so a renamed chunk nets out", () => {
    const head = m(
      ["assets/index.js", "initial", 61 * KB],
      ["assets/chunk-NEW.js", "chunk", 31 * KB],
      ["assets/Thread.js", "chunk", 13 * KB],
    );
    expect(groupDeltas(compareFiles(base, head))).toEqual(
      new Map([
        ["chunk", KB],
        ["initial", KB],
      ]),
    );
  });
});

describe("a file that changes group", () => {
  // Thread.js (13 KB) stops being lazy and loads at startup; nothing else changes.
  const head = m(
    ["assets/index.js", "initial", 60 * KB],
    ["assets/chunk-OLD.js", "chunk", 30 * KB],
    ["assets/Thread.js", "initial", 13 * KB],
  );

  it("counts before in main's group and after in this PR's", () => {
    const rows = compareFiles(base, head);
    expect(rows.find((r) => r.key === "assets/Thread.js")).toMatchObject({ group: "initial", baseGroup: "chunk", delta: 0 });
    expect(groupTotals(rows)).toEqual(
      new Map([
        ["initial", { before: 60 * KB, after: 73 * KB }],
        ["chunk", { before: 43 * KB, after: 30 * KB }],
      ]),
    );
  });

  it("fails as startup growth", () => {
    const [failure] = growthFailures(compareFiles(base, head), 5, "");
    expect(failure).toMatch(/^initial files grew by 13\.0 KB/);
  });

  it("shows the move in the report", () => {
    const rows = compareFiles(base, head);
    const text = markdown({ head, rows, budgets: checkBudgets(head, BUDGETS, new Map()), failures: [], reason: undefined });
    expect(text).toContain("| initial | 60.0 KB | 73.0 KB | +13.0 KB |");
    expect(text).toContain("| `assets/Thread.js` | chunk → initial | 13.0 KB | 13.0 KB | 0 |");
  });
});

describe("growthReason", () => {
  it.each([
    ["size-growth: adds the canvas editor", "adds the canvas editor"],
    ["Adds the editor.\n\nsize-growth: the editor is worth it\n\nTested.", "the editor is worth it"],
    ["- Size-Growth:   Mermaid 12  ", "Mermaid 12"],
    ["> size-growth: quoted", "quoted"],
  ])("finds the reason in %j", (body, reason) => expect(growthReason(body)).toBe(reason));

  it.each(["", "size-growth:", "size-growth:   ", "no size growth here", "the size-growth: line goes first"])("finds none in %j", (body) =>
    expect(growthReason(body)).toBeUndefined(),
  );
});

describe("growthFailures", () => {
  const grown = (n: number) =>
    compareFiles(
      base,
      m(["assets/index.js", "initial", 60 * KB + n], ["assets/chunk-OLD.js", "chunk", 30 * KB], ["assets/Thread.js", "chunk", 13 * KB]),
    );

  it("allows up to the limit", () => {
    expect(growthFailures(grown(5 * KB), 5, "")).toEqual([]);
  });

  it("fails a group that grows past it", () => {
    const [failure, ...rest] = growthFailures(grown(5 * KB + 1), 5, "");
    expect(rest).toEqual([]);
    expect(failure).toMatch(/^initial files grew by 5\.0 KB \(more than 5 KB\)\. .*size-growth: <why>/);
  });

  it("passes growth the PR description explains", () => {
    expect(growthFailures(grown(50 * KB), 5, "size-growth: the library page needs it")).toEqual([]);
  });

  it("ignores shrinking", () => {
    expect(growthFailures(grown(-20 * KB), 5, "")).toEqual([]);
  });
});
