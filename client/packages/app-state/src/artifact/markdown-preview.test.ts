import { describe, expect, it } from "vitest";
import { inlineSpans, markdownBlocks } from "./markdown-preview.ts";

it("only previews files on the draft, outside code fences", () => {
  const file = { name: "photo.png", sha256: "aaa", type: "image/png", size: 3 };
  const md = "![](cadenza-file:aaa)\n\n![Other](else.png)\n\n```\n![](photo.png)\n```";
  expect(markdownBlocks(md, [file]).filter((b) => b.kind === "file")).toEqual([{ kind: "file", file, alt: file.name }]);
});

describe("markdown preview", () => {
  it("splits inline runs", () => {
    expect(inlineSpans("a **b** `c` *d* _e_")).toEqual([
      { text: "a " },
      { text: "b", bold: true },
      { text: " " },
      { text: "c", code: true },
      { text: " " },
      { text: "d", italic: true },
      { text: " " },
      { text: "e", italic: true },
    ]);
    expect(inlineSpans("")).toEqual([]);
  });

  it("reads links, keeping only web and mail addresses", () => {
    expect(inlineSpans("See [docs](https://mutex.solutions).")).toEqual([
      { text: "See " },
      { text: "docs", href: "https://mutex.solutions" },
      { text: "." },
    ]);
    expect(inlineSpans("[x](javascript:alert(1))")[0]).toEqual({ text: "x" });
  });

  it("reads blocks", () => {
    const md = "# Title\n\nOne\ntwo **bold**\n\n- a\n- b\n1. x\n\n> q1\n> q2\n\n```\ncode <b>\n```\n#### deep";
    expect(markdownBlocks(md)).toEqual([
      { kind: "heading", level: 1, spans: [{ text: "Title" }] },
      { kind: "paragraph", spans: [{ text: "One\ntwo " }, { text: "bold", bold: true }] },
      { kind: "list", ordered: false, items: [[{ text: "a" }], [{ text: "b" }], [{ text: "x" }]] },
      { kind: "quote", spans: [{ text: "q1\nq2" }] },
      { kind: "code", text: "code <b>" },
      { kind: "heading", level: 3, spans: [{ text: "deep" }] },
    ]);
  });

  it("reads a table: a header over a rule of dashes, then rows as wide as the header", () => {
    const md = "Results\n| a | **b** |\n|---|:-:|\n| 1 | 2 | 3 |\n| x \\| y |\n\nafter";
    expect(markdownBlocks(md)).toEqual([
      { kind: "paragraph", spans: [{ text: "Results" }] },
      {
        kind: "table",
        head: [[{ text: "a" }], [{ text: "b", bold: true }]],
        rows: [
          [[{ text: "1" }], [{ text: "2" }]],
          [[{ text: "x | y" }], []],
        ],
      },
      { kind: "paragraph", spans: [{ text: "after" }] },
    ]);
  });

  it("leaves a line with a | as text when no rule of dashes follows", () => {
    expect(markdownBlocks("a | b\n---")).toEqual([{ kind: "paragraph", spans: [{ text: "a | b\n---" }] }]);
    expect(markdownBlocks("a | b\nc | d")).toEqual([{ kind: "paragraph", spans: [{ text: "a | b\nc | d" }] }]);
  });

  it("keeps each typed line a line, also in italics and under a checklist", () => {
    expect(markdownBlocks("Mutex Solutions\n12 _Harbour\n  Road_")).toEqual([
      { kind: "paragraph", spans: [{ text: "Mutex Solutions\n12 " }, { text: "Harbour\nRoad", italic: true }] },
    ]);
    expect(markdownBlocks("- [ ] book\nAdded later")).toEqual([
      { kind: "list", ordered: false, items: [[{ text: "book" }]], done: [false] },
      { kind: "paragraph", spans: [{ text: "Added later" }] },
    ]);
  });

  it("keeps an unclosed code block to the end", () => {
    expect(markdownBlocks("```\nx\ny")).toEqual([{ kind: "code", text: "x\ny" }]);
  });

  it("reads the boxes of a checklist, and leaves an item without one alone", () => {
    expect(markdownBlocks("- [ ] a\n- [x] b\n- c")).toEqual([
      { kind: "list", ordered: false, items: [[{ text: "a" }], [{ text: "b" }], [{ text: "c" }]], done: [false, true, undefined] },
    ]);
  });

  it("reads Windows line ends and ordered lists", () => {
    expect(markdownBlocks("1. a\r\n2) b")).toEqual([{ kind: "list", ordered: true, items: [[{ text: "a" }], [{ text: "b" }]] }]);
  });
});
