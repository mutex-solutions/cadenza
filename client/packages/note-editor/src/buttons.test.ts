// Every button of the editor on random texts and selections: no word is ever lost.
import { redo, undo } from "@codemirror/commands";
import { type EditorState, type TransactionSpec, findClusterBreak } from "@codemirror/state";
import { expect, it } from "vitest";
import { checklistItem, pictureBlock, tableBlock, tick } from "./blocks.ts";
import { wrap } from "./marks.ts";
import { numbers, stateOf } from "./test/states.ts";

const BUTTONS: Record<string, (state: EditorState) => TransactionSpec | null> = {
  Checklist: checklistItem,
  Table: tableBlock,
  Picture: (s) => pictureBlock(s, "plan.svg", "Sơ đồ"),
  Bold: (s) => wrap(s, "**"),
  Italic: (s) => wrap(s, "*"),
  Tick: (s) => tick(s, s.doc.lineAt(s.selection.main.head).number),
};

const LINES = [
  "Tiếng Việt có dấu",
  "đi chợ 🛒 mua sữa",
  "👩‍👩‍👧 family",
  "plain words",
  "",
  "  ",
  "- bullet",
  "  - inner bullet",
  "* [ ] open item",
  "- [x] done item",
  "1. first",
  "   12) inner number",
  "> quote",
  "## Heading",
  "```",
  "~~~js",
  "| a | b |",
  "| --- | --- |",
  "| 1 | **2** |",
  "---",
  "***",
  "![pic](a.png)",
  "**bold** and *italic*",
  "a `code` b",
  "trailing  ",
  "windows\r",
];

/** Letters, numbers and signs people write; not the marks a button may add or take away. */
const wordsOf = (text: string): string[] => text.match(/[\p{L}\p{M}\p{N}\p{Emoji_Presentation}\u200d]+/gu) ?? [];

/** Whether `parts` are all in `among`, in their order. */
function inOrder(parts: string[], among: string[]): boolean {
  let i = 0;
  for (const part of among) if (part === parts[i]) i++;
  return i === parts.length;
}

/** The text without the marks this button may take away: its stars, or the "x" of a tick. */
function without(name: string, text: string): string {
  if (name === "Tick") return text.replace(/\[[xX]\]/g, "[ ]");
  return name === "Bold" || name === "Italic" ? text.replaceAll("*", "") : text;
}

for (const [name, press] of Object.entries(BUTTONS)) {
  it(`${name} keeps every word in its order, and one Undo gives back the text from before`, () => {
    const below = numbers(name.length);
    let changed = 0;
    for (let n = 0; n < 3000; n++) {
      const doc = Array.from({ length: 1 + below(8) }, () => LINES[below(LINES.length)]!).join("\n");
      // Never inside an emoji: no caret stands there.
      const inside = () => findClusterBreak(doc, below(doc.length + 1), true);
      const place = () => [0, doc.length, inside(), inside()][below(4)]!;
      const start = stateOf(doc, place(), place(), { titleLine: below(2) === 0 });
      const { from, to } = start.selection.main;
      const which = JSON.stringify([doc.slice(0, from), doc.slice(from, to), doc.slice(to)]);
      const spec = press(start);
      if (!spec) continue;
      const tr = start.update(spec);
      const text = tr.state.sliceDoc();
      const [before, then] = [without(name, doc), without(name, text)];
      const told = `${which} → ${JSON.stringify(text)}`;
      expect(inOrder([...before], [...then]), told).toBe(true);
      // A caret inside a word may part it, as Return does; selected words stay whole.
      if (from !== to) expect(inOrder(wordsOf(before), wordsOf(then)), told).toBe(true);
      if (text === doc) continue;
      changed++;
      let now = tr.state;
      const target = { dispatch: (t: { state: EditorState }) => void (now = t.state) };
      expect(undo({ state: now, ...target })).toBe(true);
      expect(now.sliceDoc(), which).toBe(doc);
      expect(redo({ state: now, ...target })).toBe(true);
      expect(now.sliceDoc(), which).toBe(text);
    }
    expect(changed).toBeGreaterThan(100);
  });
}
