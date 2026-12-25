// The editor's own keys: Return goes on with a list, and ticking, bold and italic work from the keyboard.
import type { EditorView, KeyBinding } from "@codemirror/view";
import { tick, wrap } from "./blocks.ts";
import { lineInfo } from "./fences.ts";
import { continuation } from "./md.ts";

/** The kinds of line Return goes on with. The title and code are never lists, whatever they look like. */
const LISTS = new Set(["task", "bullet", "ordered"]);

/** Return continues a list or checklist; on an empty item it ends the list. */
const listReturn: KeyBinding = {
  key: "Enter",
  run(view) {
    const range = view.state.selection.main;
    const line = view.state.doc.lineAt(range.head);
    // A Windows line end is part of the line, not of its item.
    const item = line.text.replace(/\r$/, "");
    const end = line.from + item.length;
    if (!range.empty || range.head < end || !LISTS.has(lineInfo(view.state, line.number).kind)) return false;
    const next = continuation(item);
    if (next === undefined) return false;
    if (next === null) view.dispatch({ changes: { from: line.from, to: end }, userEvent: "delete" });
    else view.dispatch(view.state.replaceSelection(`\n${next}`), { userEvent: "input", scrollIntoView: true });
    return true;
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

export const noteKeys: readonly KeyBinding[] = [
  listReturn,
  { key: "Mod-Enter", run: tickHere },
  { key: "Mod-b", run: marked("**") },
  { key: "Mod-i", run: marked("*") },
];
