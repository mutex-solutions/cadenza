import { EditorState } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { noteConfig } from "./config.ts";
import { fences } from "./fences.ts";
import { selectionHere } from "./here.ts";

/** What the toolbar is told for a text in which "|" marks the caret, or two of them a selection. */
function here(marked: string, titleLine = false) {
  const anchor = marked.indexOf("|");
  const head = marked.lastIndexOf("|");
  return at(marked.replaceAll("|", ""), anchor, head === anchor ? anchor : head - 1, titleLine);
}

function at(doc: string, anchor: number, head: number, titleLine = false) {
  const config = noteConfig.of({ titleLine, pictureUrl: () => null, announce: () => undefined });
  return selectionHere(EditorState.create({ doc, selection: { anchor, head }, extensions: [fences, config] }));
}

const NONE: string[] = [];
const on = (marked: string, titleLine?: boolean) => {
  const { bold, italic } = here(marked, titleLine);
  return [...(bold ? ["bold"] : []), ...(italic ? ["italic"] : [])];
};

describe("Bold and Italic", () => {
  it.each([
    ["in a prefix", "*|cat|*s", ["italic"]],
    ["in a suffix", "care*le|ss*", ["italic"]],
    ["beside symbols", "🌸_|cat|_🌸", ["italic"]],
    ["after an unmatched code opener", "a ``b **|word|** ` c", ["bold"]],
    ["in bold words", "a **wo|rd** b", ["bold"]],
    ["with some of them selected", "a **w|or|d** b", ["bold"]],
    ["with all of them selected", "a **|word|** b", ["bold"]],
    ["before the first letter", "a **|word** b", ["bold"]],
    ["after the last letter", "a **word|** b", ["bold"]],
    ["in a list", "- **a |b|** c", ["bold"]],
    ["in a heading", "# a *b|*", ["italic"]],
    ["in italic words", "a *wo|rd* b", ["italic"]],
    ["in words that are both", "a ***wo|rd***", ["bold", "italic"]],
    ["with all words that are both selected", "***|word|***", ["bold", "italic"]],
    ["in italic words inside bold ones", "**a *|b|* c**", ["bold", "italic"]],
    ["with bold words inside italic ones selected", "*a **|b|** c*", ["bold", "italic"]],
    ["in the bold ones beside them", "**a| *b* c**", ["bold"]],
    ["in bold words of a link", "[**|a|**](b)", ["bold"]],
    ["beside code inside bold words", "**a| `b` c**", ["bold"]],
    ["in italic words around bold ones", "*a **b** |c|*", ["italic"]],
    ["in italic words that begin with bold ones", "***|a** b|*", ["italic"]],
    ["with italic words inside bold ones and their marks selected", "**|*a*|**", ["bold", "italic"]],
    ["in words with underscores", "__a _|b|___", ["bold", "italic"]],
  ])("are on %s", (_, marked, marks) => expect(on(marked)).toEqual(marks));

  it.each([
    ["bold", "a **|** b", ["bold"]],
    ["bold on a line of its own", "**|**", ["bold"]],
    ["italic", "a *|* b", ["italic"]],
    ["both on a line of its own", "***|***", ["bold", "italic"]],
    ["both among words", "a ***|*** b", ["bold", "italic"]],
    ["bold before other bold words", "a **|** b **c**", ["bold"]],
    ["italic at the end of bold words", "**one *|***", ["bold", "italic"]],
    ["italic right after a word", "word*|*", ["italic"]],
    ["italic right before a word", "a *|*word", ["italic"]],
    ["bold right after a word", "word**|** b", ["bold"]],
    ["bold among more stars on a line of its own", "***|**", ["bold"]],
  ])("are on in an empty pair: %s", (_, marked, marks) => expect(on(marked)).toEqual(marks));

  it("are on in a cell of a table", () => {
    const cell = (text: string, from: number, to: number) => at(text, from, to);
    expect(cell("| **** |", 4, 4)).toMatchObject({ bold: true, italic: false });
    expect(cell("| **word** |", 4, 8)).toMatchObject({ bold: true, italic: false });
    expect(cell("| `**word**` |", 5, 9)).toMatchObject({ bold: false, italic: false });
    // From one cell into the next, which no marks do.
    expect(cell("| **a | b** |", 4, 9)).toMatchObject({ bold: false, italic: false });
    expect(cell("| **a \\| b** |", 4, 10)).toMatchObject({ bold: true, italic: false });
  });

  it.each([
    ["between a prefix and a suffix", "*un*happy |and| care*less*"],
    ["across a prefix and a suffix", "*|un*happy and care*less|*"],
    ["inside a word with underscores", "pre__|cat|__post"],
    ["around punctuation inside a word", "a*|?|*b"],
    ["before the marks", "a |**word** b"],
    ["before the marks, a letter away", "a| **word** b"],
    ["after the marks", "a **word**| b"],
    ["with the marks selected too", "a |**word**| b"],
    ["with one mark selected too", "a **wo|rd**| b"],
    ["in the gap between two bold words", "**one**| gap |**two**"],
    ["in the gap between two italic words", "*one*| gap |*two*"],
    ["at a caret in that gap", "**one** g|ap **two**"],
    ["between two bold words that touch", "**one**|**two**"],
    ["from one bold word to the next", "**o|ne** gap **t|wo**"],
    ["from inside one bold word over a gap into another", "**|one** gap **two|**"],
    ["the same with italic words", "*|one* gap *two|*"],
    ["the same with words that are both", "***|one*** gap ***two|***"],
    ["the same over code", "x **|one** `gap` **two|** y"],
    ["with half of a mark on each side", "*|*word*|*"],
    ["over two lines", "**a|\nb|**"],
    ["between stars that are a line across", "*|**"],
  ])("are off %s", (_, marked) => expect(on(marked)).toEqual(NONE));

  it.each([
    ["words of inline code", "a `**|word|**` b"],
    ["a caret there", "a `**wo|rd**` b"],
    ["an empty pair of inline code", "a `**|**` b"],
    ["inline code with two backticks", "a ``**|word|**`` b"],
    ["shorter backticks inside code", "a ``b ` **|word|** ` c`` d"],
    ["longer backticks inside code", "a `b `` **|word|** `` c` d"],
    ["words of fenced code", "```\n**|word|**\n```"],
    ["an empty pair of fenced code", "```\n**|**\n```"],
    ["the line that opens it", "```*|*\nx\n```"],
  ])("are off in code: %s", (_, marked) => expect(on(marked)).toEqual(NONE));

  it("say only bold for code inside bold words", () => expect(on("**a `*|b|*` c**")).toEqual(["bold"]));

  it("are off in the title, which is never Markdown", () => {
    expect(on("**a|b**\nbody", true)).toEqual(NONE);
    expect(on("**|**\nbody", true)).toEqual(NONE);
    expect(on("title\n**a|b**", true)).toEqual(["bold"]);
  });
});

it("only Italic is on between two bold words of italic ones", () => {
  expect(on("***one** g|a|p **two***")).toEqual(["italic"]);
  expect(on("***|one** gap **two|***")).toEqual(["italic"]);
});

it("Bold is off where a space after the marks keeps them from making bold words", () => {
  expect(here("a **| word|** b").bold).toBe(false);
});

it("names the checklist item on the caret's line, where a selection ends", () => {
  expect(here("- [ ] a|")).toEqual({ from: 7, to: 7, task: "open", bold: false, italic: false });
  expect(here("- [x] a|").task).toBe("done");
  expect(here("- [x] |a\nb|").task).toBeNull();
});

it.each([
  ["stars", "*".repeat(64_000) + "x"],
  ["marks that never close", "*a **b _c ".repeat(6_400)],
  ["marks that never open", "*a ".repeat(10_000) + "b_ ".repeat(10_000)],
  ["backticks", "`".repeat(64_000)],
  ["halves of links", "](a".repeat(21_000)],
])("reads a line of 64,000 characters in a moment: %s", (_, doc) => {
  // A few milliseconds. A search that starts again at every mark takes several seconds.
  const start = performance.now();
  expect(at(doc, doc.length, doc.length)).toMatchObject({ bold: false, italic: false });
  expect(performance.now() - start).toBeLessThan(1000);
});
