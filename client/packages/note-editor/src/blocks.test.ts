import type { EditorState, TransactionSpec } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { checklistItem, pictureBlock, tableBlock, taskOn, tick } from "./blocks.ts";
import { wrap } from "./marks.ts";
import { after, at, shown } from "./test/states.ts";

const said: string[] = [];
const announce = (sentence: string) => void said.push(sentence);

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

describe("a checklist from selected lines", () => {
  const pressed = (marked: string, titleLine = false) => {
    const s = at(marked, { titleLine }, "¦");
    return shown(s.update(checklistItem(s)).state, "¦");
  };

  it("makes each line an item and keeps its words, selected as they were", () => {
    expect(pressed("¦hello world¦")).toBe("- [ ] ¦hello world¦");
    expect(pressed("¦hello¦ world")).toBe("- [ ] ¦hello¦ world");
    expect(pressed("milk and ¦bread\ntwo e¦ggs\nend")).toBe("- [ ] milk and ¦bread\n- [ ] two e¦ggs\nend");
  });

  it("leaves out a line the selection only reaches the start of", () => {
    expect(pressed("¦sữa\n¦trứng")).toBe("- [ ] ¦sữa\n¦trứng");
  });

  it("keeps items, the indentation of lists, numbers, empty lines and the title", () => {
    expect(pressed("¦- [x] a\n  - b\n\n1. c\n   *\td\r\ne¦")).toBe("¦- [x] a\n  - [ ] b\n\n- [ ] 1. c\n   *\t[ ] d\r\n- [ ] e¦");
    expect(pressed("Pl¦an\nmilk¦", true)).toBe("Pl¦an\n- [ ] milk¦");
    expect(pressed("¦- [ ] a\n- [x] b¦")).toBe("¦- [ ] a\n- [x] b¦");
  });

  it("takes no table and no code apart: with nothing else selected a new item goes below", () => {
    expect(pressed("¦a\n| b | c |\n| - | - |\n```\ncode\n```\nd¦")).toBe("- [ ] ¦a\n| b | c |\n| - | - |\n```\ncode\n```\n- [ ] d¦");
    expect(pressed("| ¦b¦ | c |\n| - | - |\n| 1 | 2 |\nend")).toBe("| b | c |\n| - | - |\n| 1 | 2 |\n- [ ] ¦\nend");
  });
});

describe("a table and a picture with words selected", () => {
  const pressed = (marked: string, put: (s: EditorState) => TransactionSpec) => {
    const s = at(marked, {}, "¦");
    return shown(s.update(put(s)).state, "¦");
  };
  const picture = (s: EditorState) => pictureBlock(s, "x", "P");

  it("go below the selected lines", () => {
    expect(pressed("a ¦word¦ b\nnext", picture)).toBe("a word b\n\n![P](x)\n¦\nnext");
    expect(pressed("¦one\ntwo¦\n\nnext", picture)).toBe("one\ntwo\n\n![P](x)\n¦\nnext");
    expect(pressed("¦one\n¦two", picture)).toBe("one\n\n![P](x)\n¦\ntwo");
    expect(pressed("¦one¦", tableBlock)).toBe("one\n\n| ¦ |  |\n| --- | --- |\n|  |  |\n");
  });

  it("never go into a table: they go below it", () => {
    const table = "| ¦ |  |\n| --- | --- |\n|  |  |";
    const whole = "|  |  |\n| --- | --- |\n|  |  |";
    expect(pressed(`${table}\n`, tableBlock)).toBe(`${whole}\n\n${table}\n`);
    expect(pressed("| a | b |\n| - | - |\n| 1¦ | 2 |\n| 3 | 4 |\nend", picture)).toBe(
      "| a | b |\n| - | - |\n| 1 | 2 |\n| 3 | 4 |\n\n![P](x)\n¦\nend",
    );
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
    const open = at("top\n- [ ] buy milk|", { announce });
    expect(taskOn(open, 2)).toEqual({ at: 7, checked: false, text: "buy milk" });
    expect(after(open, tick(open, 2))).toBe("top\n- [x] buy milk|");
    const done = at("* [X] |", { announce });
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
