import { beforeEach, describe, expect, it } from "vitest";
import { renderAttachment } from "./core.ts";
import { parseDelimited, tableDelimiter } from "./table-file.ts";
import { ref } from "./test/fixtures.ts";
import { flush, installIO, options } from "./test/setup.ts";

beforeEach(() => installIO(true));

describe("CSV and TSV files", () => {
  it("reads quoted cells, doubled quotes and both line ends", () => {
    expect(parseDelimited('a,b\r\n"x, y","say ""hi"""\n3,4', ",", 10)).toEqual([
      ["a", "b"],
      ["x, y", 'say "hi"'],
      ["3", "4"],
    ]);
    expect(parseDelimited("a\tb\n", "\t", 10)).toEqual([["a", "b"]]);
    expect(parseDelimited("a,b\r\n1,2", ",", 2)).toEqual([
      ["a", "b"],
      ["1", "2"],
    ]);
    expect(parseDelimited("1\n2\n3\n4", ",", 2)).toHaveLength(2);
    expect(tableDelimiter("Refunds.CSV")).toBe(",");
    expect(tableDelimiter("notes.txt")).toBe("");
  });

  it("shows a CSV upload's first rows as a table under its card, as text", async () => {
    const o = options({ fetchText: async () => "name,amount\n<b>Ann</b>,12\nBo,3" });
    const el = renderAttachment({ index: 0, file: ref("./refunds.csv", "application/octet-stream") }, o);
    document.body.append(el);
    await flush();
    await flush();
    const cells = [...el.querySelectorAll("table.cz-table td")].map((c) => c.textContent);
    expect([...el.querySelectorAll("table.cz-table th")].map((c) => c.textContent)).toEqual(["name", "amount"]);
    expect(cells).toEqual(["<b>Ann</b>", "12", "Bo", "3"]);
    const card = el.querySelector(".cz-file")!;
    expect(card.compareDocumentPosition(el.querySelector("table")!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(el.querySelector("table b")).toBeNull();
    expect(el.querySelector(".cz-file button")?.textContent).toBe("Download");
  });

  it("reads the preview limit in English and the rows in the artifact language", async () => {
    const o = options({ fetchText: async () => "name,amount\n" + "Mai,3\n".repeat(101) });
    const el = renderAttachment({ index: 0, file: ref("./refunds.csv", "application/octet-stream") }, o);
    el.lang = "vi";
    await flush();
    await flush();
    expect(el.querySelector("td")?.closest("[lang]")?.getAttribute("lang")).toBe("vi");
    expect(el.querySelector(".cz-note")?.closest("[lang]")?.getAttribute("lang")).toBe("en");
  });

  it.each([
    ["both limits", 40, 120, "The first 100 rows and 30 columns. Download the file for the rest."],
    ["the columns alone", 31, 5, "The first 30 columns. Download the file for the rest."],
    ["the rows alone", 30, 101, "The first 100 rows. Download the file for the rest."],
    ["nothing when all of it shows", 30, 100, undefined],
  ])("says %s", async (_, columns, rows, note) => {
    const line = Array.from({ length: columns }, (_, i) => `c${i}`).join(",");
    // Empty cells at the end of a line are no columns that somebody misses.
    const o = options({ fetchText: async () => `${line},,,\n`.repeat(rows + 1) });
    const el = renderAttachment({ index: 0, file: ref("./wide.csv", "text/csv") }, o);
    await flush();
    await flush();
    expect(el.querySelectorAll("th")).toHaveLength(Math.min(columns + 3, 30));
    expect(el.querySelector(".cz-note")?.textContent).toBe(note);
  });

  it("leaves a CSV with only headings as a download", async () => {
    const o = options({ fetchText: async () => "name,amount\n" });
    const el = renderAttachment({ index: 0, file: ref("./refunds.csv", "text/csv") }, o);
    await flush();
    await flush();
    expect(el.querySelector("table")).toBeNull();
    expect(el.querySelector(".cz-file button")?.textContent).toBe("Download");
  });

  it("leaves other files as a card", async () => {
    const o = options();
    const el = renderAttachment({ index: 0, file: ref("./blob.bin", "application/octet-stream") }, o);
    await flush();
    expect(el.querySelector("table")).toBeNull();
    expect(o.fetchText).not.toHaveBeenCalled();
  });
});
