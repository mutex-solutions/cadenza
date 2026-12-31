// Edits that put a whole thing at the caret: a checklist item, a table, a picture, a tick. Each is one change,
// so undo takes it back in one step.
import { noteEditor } from "@cadenza/strings/noteEditor";
import { type ChangeSpec, type EditorState, type TransactionSpec } from "@codemirror/state";
import { noteConfig } from "./config.ts";
import { fences, lineInfo } from "./fences.ts";

const EMPTY_TABLE = "|  |  |\n| --- | --- |\n|  |  |";
/** Where the caret goes in a new table: inside its first cell. */
const FIRST_CELL = 2;
/** The kinds of line that become an item where Checklist finds them selected: not the title, code or a table. */
const ITEMS = new Set(["text", "heading", "quote", "image", "bullet", "ordered"]);

/** A picture name as it may stand between the brackets of a Markdown picture. */
function asTarget(name: string): string {
  return name.replace(/[\s()<>%]/g, (c) => (c === "(" ? "%28" : c === ")" ? "%29" : encodeURIComponent(c)));
}

const blank = (state: EditorState, n: number): boolean => n < 1 || n > state.doc.lines || state.doc.line(n).text.trim() === "";

/** The first and the last line of the selection, without one it only reaches the start of. */
function selectedLines(state: EditorState): { first: number; last: number } {
  const { from, to } = state.selection.main;
  const last = state.doc.lineAt(to);
  return { first: state.doc.lineAt(from).number, last: from < to && to === last.from ? last.number - 1 : last.number };
}

/**
 * Where something new goes: at the caret, or at the end of the last selected line, so that nothing is replaced. From
 * the title it goes under it, since the title is never Markdown, and from a table below the whole table.
 */
function placeOf(state: EditorState): { at: number; title: boolean } {
  const { empty, head } = state.selection.main;
  let n = selectedLines(state).last;
  const { kind } = lineInfo(state, n);
  if (empty && kind !== "title" && kind !== "table") return { at: head, title: false };
  while (kind === "table" && n < state.doc.lines && lineInfo(state, n + 1).kind === "table") n++;
  return { at: state.doc.line(n).to, title: kind === "title" };
}

/**
 * Puts a block on lines of its own at the caret or below the selected lines, with an empty line between it and text
 * above or below, so it reads as a block and not as part of a paragraph. Nothing is replaced: spaces and line ends
 * around it stay. `caret` is where the caret ends up inside the block.
 */
function ownBlock(state: EditorState, block: string, caret?: number): TransactionSpec {
  const { at, title } = placeOf(state);
  const line = state.doc.lineAt(at);
  const head = state.sliceDoc(line.from, at);
  const rest = state.sliceDoc(at, line.to);
  // Spaces before the caret stay behind as the empty line above the block.
  const lineAbove = title || head !== "" || !blank(state, line.number - 1);
  const before = !title && head.trim() !== "" ? "\n\n" : lineAbove ? "\n" : "";
  // Text after the caret moves down past an empty line. Otherwise the block ends its line, and one empty line
  // follows it: the one that is there already, or a new one.
  const emptyLineFollows = line.number < state.doc.lines && blank(state, line.number + 1);
  const textAfter = rest.trim() !== "";
  const after = textAfter ? "\n\n" : emptyLineFollows ? "" : "\n";
  const below = textAfter ? 2 : after ? 1 : rest.length + 1;
  return {
    changes: { from: at, insert: `${before}${block}${after}` },
    selection: { anchor: at + before.length + (caret ?? block.length + below) },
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

/** What makes a line a checklist item, before its words. A bullet keeps its sign, a number stays with the words. */
function asItem(state: EditorState, n: number): ChangeSpec | null {
  const line = state.doc.line(n);
  const { kind } = lineInfo(state, n);
  if (!ITEMS.has(kind)) return null;
  const at = (kind === "bullet" ? /^\s*[-*+]\s/ : /^\s*/).exec(line.text)?.[0].length ?? 0;
  return { from: line.from + at, insert: kind === "bullet" ? "[ ] " : "- [ ] " };
}

/**
 * Makes each selected line a checklist item. Without a selection the caret's line becomes one when the caret is at its
 * start, else a new line does; so it does when no selected line can be an item, as in a table.
 */
export function checklistItem(state: EditorState): TransactionSpec {
  if (!state.selection.main.empty) {
    const { first, last } = selectedLines(state);
    const lines = Array.from({ length: last - first + 1 }, (_, i) => first + i);
    const changes = lines.map((n) => asItem(state, n)).filter((c) => c !== null);
    if (changes.length) return { changes, userEvent: "input" };
    if (lines.some((n) => lineInfo(state, n).task)) return {};
  }
  const { at, title } = placeOf(state);
  const insert = `${!title && at === state.doc.lineAt(at).from ? "" : "\n"}- [ ] `;
  return { changes: { from: at, insert }, selection: { anchor: at + insert.length }, userEvent: "input", scrollIntoView: true };
}

/**
 * The checklist item on line `n`, or null when that line is none.
 * @internal Exported for its tests.
 */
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
