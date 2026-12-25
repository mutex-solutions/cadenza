import { EditorState, type TransactionSpec } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { checklistItem, pictureBlock, tableBlock, taskOn, tick, wrap } from "./blocks.ts";
import { noteConfig } from "./config.ts";
import { fences } from "./fences.ts";

const said: string[] = [];

/** A state from a text in which "|" marks the caret, or two of them a selection. */
function at(marked: string, more: { titleLine?: boolean; readOnly?: boolean } = {}): EditorState {
  const anchor = marked.indexOf("|");
  const head = marked.lastIndexOf("|");
  const doc = marked.replaceAll("|", "");
  return EditorState.create({
    doc,
    selection: { anchor, head: head === anchor ? anchor : head - 1 },
    extensions: [
      EditorState.lineSeparator.of("\n"),
      EditorState.readOnly.of(more.readOnly ?? false),
      fences,
      noteConfig.of({ titleLine: more.titleLine ?? false, pictureUrl: () => null, announce: (s) => said.push(s) }),
    ],
  });
}

/** The text after a change, with "|" where the caret ended up. */
function after(state: EditorState, spec: TransactionSpec | null): string {
  if (!spec) return "nothing";
  const next = state.update(spec).state;
  const text = next.sliceDoc();
  const { from, to } = next.selection.main;
  return from === to ? `${text.slice(0, from)}|${text.slice(from)}` : `${text.slice(0, from)}|${text.slice(from, to)}|${text.slice(to)}`;
}

describe("a picture at the caret", () => {
  it("gets a line of its own, apart from the text around it", () => {
    expect(after(at("|"), pictureBlock(at("|"), "a.png", "Plan"))).toBe("![Plan](a.png)\n|");
    const end = at("note|");
    expect(after(end, pictureBlock(end, "a.png", "Plan"))).toBe("note\n\n![Plan](a.png)\n|");
    const middle = at("be|fore\nnext");
    expect(after(middle, pictureBlock(middle, "a.png", "Plan"))).toBe("be\n\n![Plan](a.png)\n\n|fore\nnext");
    const between = at("above\n|\nbelow");
    expect(after(between, pictureBlock(between, "a.png", "Plan"))).toBe("above\n\n![Plan](a.png)\n|\nbelow");
  });

  it("leaves the spaces and the line end around the caret as they are", () => {
    const cases = [
      ["note|  \r\nnext", "note\n\n![P](x)\n|  \r\nnext"],
      ["a\n  |\nb", "a\n  \n![P](x)\n|\nb"],
      ["a\r\n|\r\nb", "a\r\n\n![P](x)\n|\r\nb"],
      ["|  \n\nb", "![P](x)  \n|\nb"],
    ] as const;
    for (const [from, to] of cases) expect(after(at(from), pictureBlock(at(from), "x", "P"))).toBe(to);
  });

  it("writes a name with spaces or brackets so that it still reads as one picture", () => {
    const s = at("|");
    expect(after(s, pictureBlock(s, "my photo (1).png", "a [b]\nc"))).toBe("![a  b  c](my%20photo%20%281%29.png)\n|");
  });
});

describe("a table at the caret", () => {
  it("is two empty columns with the caret in the first cell", () => {
    const s = at("text|");
    expect(after(s, tableBlock(s))).toBe("text\n\n| | |  |\n| --- | --- |\n|  |  |\n");
  });
});

describe("a checklist item at the caret", () => {
  it("turns the line into an item at its start, and starts a new line anywhere else", () => {
    expect(after(at("|milk"), checklistItem(at("|milk")))).toBe("- [ ] |milk");
    expect(after(at("note|"), checklistItem(at("note|")))).toBe("note\n- [ ] |");
  });
});

describe("with the caret in the title", () => {
  const titled = (marked: string) => at(marked, { titleLine: true });

  it("a picture, a table and a checklist item go under it", () => {
    for (const title of ["|", "|\n", "Pl|an", "Pl|a|n\n"]) {
      const words = title.replaceAll("|", "").split("\n")[0];
      for (const put of [(s: EditorState) => pictureBlock(s, "x", "P"), tableBlock, checklistItem]) {
        const s = titled(title);
        expect(s.update(put(s)).state.doc.line(1).text).toBe(words);
        expect(s.update(put(s)).state.doc.line(2).text).toMatch(/^(!\[P\]\(x\)|\| {2}\| {2}\||- \[ \] )$/);
      }
    }
    expect(after(titled("Pl|an\nbody"), pictureBlock(titled("Pl|an\nbody"), "x", "P"))).toBe("Plan\n![P](x)\n|\nbody");
    expect(after(titled("Pl|an\nbody"), checklistItem(titled("Pl|an\nbody")))).toBe("Plan\n- [ ] |\nbody");
  });

  it("bold and italic write no marks into it", () => {
    expect(after(titled("|Plan|\nbody"), wrap(titled("|Plan|\nbody"), "**"))).toBe("|Plan|\nbody");
  });
});

describe("a tick", () => {
  it("changes one character and says what the item is now", () => {
    said.length = 0;
    const open = at("top\n- [ ] buy milk|");
    expect(taskOn(open, 2)).toEqual({ at: 7, checked: false, text: "buy milk" });
    expect(after(open, tick(open, 2))).toBe("top\n- [x] buy milk|");
    const done = at("* [X] |");
    expect(after(done, tick(done, 1))).toBe("* [ ] |");
    expect(said).toEqual(["Done: buy milk", "Not done: Checklist item"]);
  });

  it("does nothing on a line that is no item, inside code, on the title or on a page that can't be edited", () => {
    expect(tick(at("plain|"), 1)).toBeNull();
    expect(tick(at("```\n- [ ] in code|\n```"), 2)).toBeNull();
    expect(tick(at("- [ ] title|\nbody", { titleLine: true }), 1)).toBeNull();
    expect(tick(at("- [ ] locked|", { readOnly: true }), 1)).toBeNull();
  });
});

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
});
