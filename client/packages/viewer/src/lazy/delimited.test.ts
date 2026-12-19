import { afterEach, describe, expect, it, vi } from "vitest";
import { delimitedReaders } from "./delimited.ts";

afterEach(() => vi.restoreAllMocks());

describe("delimitedReaders", () => {
  it("reads CSV, TSV and other delimiters into rows keyed by the header, quotes and all", () => {
    expect(delimitedReaders.csv!('x,y\na,1\n"b, c",2\n', {})).toEqual([
      { x: "a", y: "1" },
      { x: "b, c", y: "2" },
    ]);
    expect(delimitedReaders.tsv!("x\ty\na\t1")).toEqual([{ x: "a", y: "1" }]);
    expect(delimitedReaders.dsv!("x|y\na|1", { delimiter: "|" })).toEqual([{ x: "a", y: "1" }]);
  });

  it("uses a given header for headerless data and fills short rows", () => {
    expect(delimitedReaders.csv!("a,1\nb", { header: ["x", "y"] })).toEqual([
      { x: "a", y: "1" },
      { x: "b", y: "" },
    ]);
  });

  it("never evaluates a string, so it works under a CSP without 'unsafe-eval'", () => {
    const fn = vi.spyOn(globalThis, "Function");
    delimitedReaders.csv!("x,y\na,1");
    expect(fn).not.toHaveBeenCalled();
  });

  it("is read as text by vega", () => {
    expect(delimitedReaders.csv!.responseType).toBe("text");
  });
});
