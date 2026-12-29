import { describe, expect, it } from "vitest";
import { continuation, fenceAfter, lineClass, scanLine, scanLines } from "./md.ts";

const hidden = (text: string): string =>
  scanLine(text, "")
    .spans.filter((s) => s.kind === "syntax")
    .map((s) => text.slice(s.from, s.to))
    .join("|");

describe("the Markdown line scanner", () => {
  it("names each kind of line", () => {
    const kinds = scanLines([
      "# T",
      "",
      "text",
      "- [ ] a",
      "* b",
      "1. c",
      "> q",
      "| a | b |",
      "![x](y.png)",
      "---",
      "```",
      "# not a title",
      "```",
    ]);
    expect(kinds.map((k) => k.kind)).toEqual([
      "heading",
      "blank",
      "text",
      "task",
      "bullet",
      "ordered",
      "quote",
      "table",
      "image",
      "rule",
      "fence",
      "code",
      "fence",
    ]);
  });

  it("gives ranges into the text and never text of its own", () => {
    expect(hidden("## A **b** and *c* `d` ~~e~~ [f](http://g)")).toBe("## |**|**|*|*|`|`|~~|~~|[|](http://g)");
    const strong = scanLine("a **b c** d", "").spans.find((s) => s.kind === "strong");
    expect("a **b c** d".slice(strong?.from, strong?.to)).toBe("b c");
  });

  it("reads three stars as bold and italic at once", () => {
    const text = "a ***b c*** d";
    expect(hidden(text)).toBe("***|***");
    const styled = scanLine(text, "").spans.filter((s) => s.kind !== "syntax");
    expect(styled.map((s) => [s.kind, text.slice(s.from, s.to)])).toEqual([
      ["strong", "b c"],
      ["em", "b c"],
    ]);
  });

  it("reads a line that ends the Windows way like any other", () => {
    expect(scanLine("![x](y.png)\r", "").image).toEqual({ alt: "x", src: "y.png" });
    expect(scanLine("| a | b |\r", "").kind).toBe("table");
    expect(scanLine("---\r", "").kind).toBe("rule");
    expect(fenceAfter("```\r", "```")).toBe("");
  });

  it("leaves half-typed and odd marks alone", () => {
    expect(hidden("a ** b and *c")).toBe("");
    expect(hidden("2 * 3 * 4")).toBe("");
    expect(hidden("snake_case_name stays, and so does a*b*c")).toBe("");
  });

  it("finds the one character a tick flips", () => {
    const task = scanLine("  - [x] done", "").task;
    expect(task).toEqual({ from: 2, to: 8, mark: 5, checked: true });
    expect("  - [x] done"[task?.mark ?? 0]).toBe("x");
    expect(scanLine("- [ ]no space", "").task).toBeUndefined();
  });

  it("reads a picture line's name and description", () => {
    expect(scanLine("![Sơ đồ](a-b.png)", "").image).toEqual({ alt: "Sơ đồ", src: "a-b.png" });
    expect(scanLine("text ![x](y.png)", "").image).toBeUndefined();
  });

  it("follows code fences, which only the same kind and length closes", () => {
    expect(fenceAfter("```ts", "")).toBe("```");
    expect(fenceAfter("~~~", "```")).toBe("```");
    expect(fenceAfter("````", "```")).toBe("");
    expect(fenceAfter("text", "```")).toBe("```");
    expect(scanLine("- [ ] inside", "```").kind).toBe("code");
    expect(fenceAfter("````js", "````")).toBe("````");
    expect(scanLine("````js", "````").kind).toBe("code");
    expect(fenceAfter("```a``` in a sentence", "")).toBe("");
  });

  it("continues lists on Return and ends them on an empty item", () => {
    expect(continuation("- [x] done")).toBe("- [ ] ");
    expect(continuation("  * item")).toBe("  * ");
    expect(continuation("9. nine")).toBe("10. ");
    expect(continuation("3) three")).toBe("4) ");
    expect(continuation("- [ ] ")).toBeNull();
    expect(continuation("- ")).toBeNull();
    expect(continuation("plain")).toBeUndefined();
  });

  it("gives each line its look", () => {
    expect(lineClass(scanLine("### t", ""))).toBe("md-h md-h3");
    expect(lineClass(scanLine("- [x] t", ""))).toBe("md-task md-done");
    expect(lineClass(scanLine("| a |", ""))).toBe("md-table");
    expect(lineClass(scanLine("plain", ""))).toBe("");
  });
});

it("reads a long line of marks that never close without going to its end from each", () => {
  for (const mark of ["[", "**a ", "_a ", "~~a "]) {
    const line = `**b** ${mark.repeat(Math.floor(100_000 / mark.length))}`;
    const start = performance.now();
    expect(scanLine(line, "").spans.map((s) => s.kind)).toEqual(["syntax", "strong", "syntax"]);
    expect(performance.now() - start, mark).toBeLessThan(2000);
  }
});

it("still draws a long bold run and a long link", () => {
  expect(hidden(`a **${"b ".repeat(900)}c** [${"d".repeat(400)}](https://a.test/${"e".repeat(1500)})`)).toMatch(
    /^\*\*\|\*\*\|\[\|\]\(https/,
  );
});

it("finds formatting after a long unfinished list of references", { timeout: 500 }, () => {
  const references = "[draft ".repeat(14000);
  expect(hidden(references + "**end**")).toBe("**|**");
});

it("keeps reading after an unfinished reference or a longer opening code mark", () => {
  expect(hidden("[one] [two](here) and ``three`")).toBe("[|](here)|`|`");
  expect(hidden("*one *two **three** and `four`")).toBe("*|*|`|`");
});
