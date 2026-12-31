// The editor's own keys: Return goes on with a list, and ticking, bold and italic work from the keyboard.
import { redo } from "@codemirror/commands";
import type { EditorState, TransactionSpec } from "@codemirror/state";
import { EditorView, type KeyBinding } from "@codemirror/view";
import { tick } from "./blocks.ts";
import { lineInfo } from "./fences.ts";
import { wrap } from "./marks.ts";
import { continuation } from "./md.ts";

/** The kinds of line Return goes on with. The title and code are never lists, whatever they look like. */
const LISTS = new Set(["task", "bullet", "ordered"]);

/** What Return does in a list or checklist: it goes on with it, and on an empty item ends it. Null anywhere else. */
export function listReturn(state: EditorState): TransactionSpec | null {
  const range = state.selection.main;
  const line = state.doc.lineAt(range.head);
  // A Windows line end is part of the line, not of its item.
  const item = line.text.replace(/\r$/, "");
  const end = line.from + item.length;
  if (!range.empty || range.head < end || !LISTS.has(lineInfo(state, line.number).kind)) return null;
  const next = continuation(item);
  if (next === undefined) return null;
  if (next === null) return { changes: { from: line.from, to: end }, userEvent: "delete" };
  return { ...state.replaceSelection(`\n${next}`), userEvent: "input", scrollIntoView: true };
}

const returnKey: KeyBinding = {
  key: "Enter",
  run(view) {
    const change = listReturn(view.state);
    if (change) view.dispatch(change);
    return change !== null;
  },
};

/** Ticks the checklist item the caret is on. False on any other line, so the key keeps its usual meaning there. */
export function tickHere(view: EditorView): boolean {
  const change = tick(view.state, view.state.doc.lineAt(view.state.selection.main.head).number);
  if (change) view.dispatch(change);
  return change !== null;
}

const marked = (mark: "**" | "*") => (view: EditorView) => {
  if (view.state.readOnly) return false;
  view.dispatch(wrap(view.state, mark));
  return true;
};

/**
 * Redo with Shift, on every system. The key list looks a letter up as it was typed, without Shift: with Caps Lock on
 * that is "z", and it would find Undo.
 */
export const redoKey = EditorView.domEventHandlers({
  keydown(event, view) {
    if (event.key !== "z" || !event.shiftKey || event.altKey || !(event.ctrlKey || event.metaKey)) return false;
    redo(view);
    event.preventDefault();
    return true;
  },
});

export const noteKeys: readonly KeyBinding[] = [
  returnKey,
  { key: "Mod-Enter", run: tickHere },
  { key: "Mod-b", run: marked("**") },
  { key: "Mod-i", run: marked("*") },
  { key: "Mod-Shift-z", run: redo, preventDefault: true },
];
