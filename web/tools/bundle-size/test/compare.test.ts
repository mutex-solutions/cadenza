import { describe, expect, it } from "vitest";
import { KB } from "../src/baseline.ts";
import { compareFiles, groupDeltas, growthFailures, growthReason } from "../src/compare.ts";
import type { FileSize, Measurement } from "../src/measure.ts";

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
      { key: "assets/chunk-NEW.js", group: "chunk", before: 0, after: 31 * KB, delta: 31 * KB },
      { key: "assets/chunk-OLD.js", group: "chunk", before: 30 * KB, after: 0, delta: -30 * KB },
      { key: "assets/index.js", group: "initial", before: 60 * KB, after: 61 * KB, delta: KB },
      { key: "assets/Thread.js", group: "chunk", before: 13 * KB, after: 13 * KB, delta: 0 },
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
