// Edits that put a whole thing at the caret: a checklist item, a table, a picture, a tick. Each is one change,
// so undo takes it back in one step.
import { noteEditor } from "@cadenza/strings/noteEditor";
import { type EditorState, type TransactionSpec } from "@codemirror/state";
import { noteConfig } from "./config.ts";
import { fences, lineInfo } from "./fences.ts";

const EMPTY_TABLE = "|  |  |\n| --- | --- |\n|  |  |";
/** Where the caret goes in a new table: inside its first cell. */
const FIRST_CELL = 2;

/** A picture name as it may stand between the brackets of a Markdown picture. */
function asTarget(name: string): string {
  return name.replace(/[\s()<>%]/g, (c) => (c === "(" ? "%28" : c === ")" ? "%29" : encodeURIComponent(c)));
}

const blank = (state: EditorState, n: number): boolean => n < 1 || n > state.doc.lines || state.doc.line(n).text.trim() === "";

/** Where a block goes: the selection, or the end of the title when it starts there, since the title is never Markdown. */
function placeOf(state: EditorState): { from: number; to: number; title: boolean } {
  const { from, to } = state.selection.main;
  const line = state.doc.lineAt(from);
  const title = line.number === 1 && state.facet(noteConfig).titleLine;
  return title ? { from: line.to, to: line.to, title } : { from, to, title };
}

/**
 * Puts a block on lines of its own at the caret, with an empty line between it and text above or below, so it
 * reads as a block and not as part of a paragraph. Only the selection is replaced: spaces and line ends around it
 * stay. `caret` is where the caret ends up inside the block.
 */
function ownBlock(state: EditorState, block: string, caret?: number): TransactionSpec {
  const { from, to, title } = placeOf(state);
  const first = state.doc.lineAt(from);
  const last = state.doc.lineAt(to);
  const head = state.sliceDoc(first.from, from);
  const rest = state.sliceDoc(to, last.to);
  // Spaces before the caret stay behind as the empty line above the block.
  const lineAbove = title || head !== "" || !blank(state, first.number - 1);
  const before = !title && head.trim() !== "" ? "\n\n" : lineAbove ? "\n" : "";
  // Text after the caret moves down past an empty line. Otherwise the block ends its line, and one empty line
  // follows it: the one that is there already, or a new one.
  const emptyLineFollows = last.number < state.doc.lines && blank(state, last.number + 1);
  const textAfter = rest.trim() !== "";
  const after = textAfter ? "\n\n" : emptyLineFollows ? "" : "\n";
  const below = textAfter ? 2 : after ? 1 : rest.length + 1;
  return {
    changes: { from, to, insert: `${before}${block}${after}` },
    selection: { anchor: from + before.length + (caret ?? block.length + below) },
    userEvent: "input",
    scrollIntoView: true,
  };
}

export function pictureBlock(state: EditorState, name: string, description: string): TransactionSpec {
  return ownBlock(state, `![${description.replace(/[[\]\n]/g, " ")}](${asTarget(name)})`);
}

export function tableBlock(state: EditorState): TransactionSpec {
  return ownBlock(state, EMPTY_TABLE, FIRST_CELL);
}

/** Starts a checklist item: the caret's line becomes one when the caret is at its start, else a new line does. */
export function checklistItem(state: EditorState): TransactionSpec {
  const { from, to, title } = placeOf(state);
  const insert = `${!title && from === state.doc.lineAt(from).from ? "" : "\n"}- [ ] `;
  return { changes: { from, to, insert }, selection: { anchor: from + insert.length }, userEvent: "input", scrollIntoView: true };
}

/** The checklist item on line `n`, or null when that line is none. */
export function taskOn(state: EditorState, n: number): { at: number; checked: boolean; text: string } | null {
  if (!state.field(fences, false)) return null;
  const line = state.doc.line(n);
  const task = lineInfo(state, n).task;
  return task ? { at: line.from + task.mark, checked: task.checked, text: line.text.slice(task.to).trim() } : null;
}

/** Ticks or unticks the item on line `n` by changing its one character, and says so to a screen reader. */
export function tick(state: EditorState, n: number): TransactionSpec | null {
  const task = taskOn(state, n);
  if (!task || state.readOnly) return null;
  const item = task.text || noteEditor.item;
  state.facet(noteConfig).announce(task.checked ? noteEditor.notDone(item) : noteEditor.done(item));
  return { changes: { from: task.at, to: task.at + 1, insert: task.checked ? " " : "x" }, userEvent: "input.tick" };
}

/** True when the selection already has the mark around it. Three stars are both marks, so one star may be half of a "**". */
function hasMark(before: string, after: string, mark: string): boolean {
  const has = (stars: number): boolean => (mark.length === 2 ? stars >= 2 : stars % 2 === 1);
  return has(/\**$/.exec(before)?.[0].length ?? 0) && has(/^\**/.exec(after)?.[0].length ?? 0);
}

/** Wraps the selection in "**" or "*", or takes the mark away when it is already there. The title takes no marks. */
export function wrap(state: EditorState, mark: "**" | "*"): TransactionSpec {
  if (placeOf(state).title) return {};
  const { from, to } = state.selection.main;
  const inside = state.sliceDoc(from, to);
  const around = hasMark(state.sliceDoc(state.doc.lineAt(from).from, from), state.sliceDoc(to, state.doc.lineAt(to).to), mark);
  if (around) {
    return {
      changes: [
        { from: from - mark.length, to: from },
        { from: to, to: to + mark.length },
      ],
      userEvent: "input",
    };
  }
  return {
    changes: { from, to, insert: `${mark}${inside}${mark}` },
    selection: { anchor: from + mark.length, head: to + mark.length },
    userEvent: "input",
  };
}
