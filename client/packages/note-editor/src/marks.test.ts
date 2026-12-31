import { undo } from "@codemirror/commands";
import type { EditorState } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { selectionHere } from "./here.ts";
import { wrap } from "./marks.ts";
import { markedWords } from "./pairs.ts";
import { after, at, numbers, shown, stateOf } from "./test/states.ts";

describe("bold and italic", () => {
  it("wrap the selection and keep it selected", () => {
    expect(after(at("a |word| b"), wrap(at("a |word| b"), "**"))).toBe("a **|word|** b");
  });

  it("take the marks away again", () => {
    expect(after(at("a **|word|** b"), wrap(at("a **|word|** b"), "**"))).toBe("a |word| b");
  });

  it("can both be on one word, and each goes away alone", () => {
    expect(after(at("a **|word|** b"), wrap(at("a **|word|** b"), "*"))).toBe("a ***|word|*** b");
    expect(after(at("a *|word|* b"), wrap(at("a *|word|* b"), "**"))).toBe("a ***|word|*** b");
    expect(after(at("***|word|***"), wrap(at("***|word|***"), "*"))).toBe("**|word|**");
    expect(after(at("***|word|***"), wrap(at("***|word|***"), "**"))).toBe("*|word|*");
  });

  it("open an empty pair at a caret", () => {
    expect(after(at("a |"), wrap(at("a |"), "*"))).toBe("a *|*");
  });

  it("leave blanks and line ends at the edges outside the marks", () => {
    expect(after(at("|hello |world"), wrap(at("|hello |world"), "**"))).toBe("**|hello|** world");
    expect(after(at("|hello\n|world"), wrap(at("|hello\n|world"), "**"))).toBe("**|hello|**\nworld");
    expect(after(at("|hello\r\n|world"), wrap(at("|hello\r\n|world"), "*"))).toBe("*|hello|*\r\nworld");
    expect(after(at("| hello| world"), wrap(at("| hello| world"), "*"))).toBe(" *|hello|* world");
    expect(after(at("a|  |b"), wrap(at("a|  |b"), "**"))).toBe("a|  |b");
  });

  it("mark each line and each cell by itself, after the signs of a list, a heading or a quote", () => {
    const cases = [
      ["¦hello\nworld¦", "**¦hello**\n**world¦**"],
      ["¦- a\n  1. b\n\n- [ ] c¦", "- **¦a**\n  1. **b**\n\n- [ ] **c¦**"],
      ["¦## a\n> b\n> - c¦", "## **¦a**\n> **b**\n> - **c¦**"],
      ["¦a\n---\n![p](x)\n```\nb\n```\nc¦", "**¦a**\n---\n![p](x)\n```\nb\n```\n**c¦**"],
      ["¦| a | b c |\n| :-- | - |\n|  | d |¦", "| **¦a** | **b c** |\n| :-- | - |\n|  | **d¦** |"],
      ["¦line\\\nnext¦", "**¦line**\\\n**next¦**"],
    ] as const;
    for (const [from, to] of cases) {
      const s = at(from, {}, "¦");
      expect(shown(s.update(wrap(s, "**")).state, "¦")).toBe(to);
    }
  });

  it("take the marks away from lines that all have them, also when the marks are selected with the words", () => {
    const cases = [
      ["¦**a**\n- **b**¦", "¦a\n- b¦"],
      ["**¦a**\n**b¦**", "¦a\nb¦"],
      ["¦**a**¦", "¦a¦"],
    ] as const;
    for (const [from, to] of cases) {
      const s = at(from, {}, "¦");
      expect(shown(s.update(wrap(s, "**")).state, "¦")).toBe(to);
    }
    // One line without them: it gets them, and the others keep theirs.
    const some = at("¦*a*\nb¦", {}, "¦");
    expect(some.update(wrap(some, "*")).state.sliceDoc()).toBe("*a*\n*b*");
  });
});

const WORDS = ["Tiếng Việt", "sữa", "a", "bánh mì", "đi chợ", "two words", "x1"];
const STARTS = ["", "", "", "- ", "  - ", "* ", "1. ", "- [ ] ", "- [x] ", "## ", "> "];

it("on 3,000 random texts the words read as bold or italic, pressing twice or Undo gives the text from before", () => {
  const below = numbers(29);
  const one = <T>(list: readonly T[]): T => list[below(list.length)]!;
  let marked = 0;
  for (let n = 0; n < 3000; n++) {
    const words: [number, number][] = [];
    let doc = "";
    for (let lines = 1 + below(5), i = 0; i < lines; i++) {
      if (i) doc += one(["\n", "\n", "\n\n", "\r\n", "  \n"]);
      doc += one(STARTS);
      const from = doc.length;
      doc += one(WORDS);
      words.push([from, doc.length]);
    }
    // From the start of a line's words, or before them, to the end of a line's words, or the blanks behind them.
    const [first, last] = [below(words.length), below(words.length)].sort((a, b) => a - b) as [number, number];
    const from = below(2) ? words[first]![0] : doc.lastIndexOf("\n", words[first]![0] - 1) + 1;
    const to = below(2) ? words[last]![1] : (words[last + 1]?.[0] ?? doc.length);
    const chosen = words.filter(([a, b]) => a >= from && b <= to);
    const [mark, kind] = one([
      ["**", "bold"],
      ["*", "italic"],
    ] as const);
    const start = below(2) ? stateOf(doc, from, to) : stateOf(doc, to, from);
    let now: EditorState = start.update(wrap(start, mark)).state;
    const text = now.sliceDoc();
    const stars = text.split("\n").flatMap((line) => markedWords(line, -1, false).filter((m) => m.kind === kind && m.to > m.from));
    expect(stars.length, text).toBe(chosen.length);
    expect(text.replaceAll("*", "")).toBe(doc.replaceAll("*", ""));
    expect(text.length).toBe(doc.length + 2 * mark.length * chosen.length);
    if (chosen.length === 1) expect(selectionHere(now)[kind], text).toBe(true);
    marked += chosen.length;
    let undone = now;
    undo({ state: now, dispatch: (tr) => (undone = tr.state) });
    expect(undone.sliceDoc()).toBe(doc);
    now = now.update(wrap(now, mark)).state;
    expect(now.sliceDoc()).toBe(doc);
  }
  expect(marked).toBeGreaterThan(5000);
});
