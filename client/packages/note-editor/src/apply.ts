// Bringing another version of the note into the editor without disturbing the person writing in it.
import { Annotation, type ChangeSet, EditorSelection, type EditorState, Transaction } from "@codemirror/state";
import { changesBetween } from "./version.ts";

/** Marks a change that came from another version, not from the person writing. */
export const fromVersion = Annotation.define<boolean>();

/** The change that turns the text into `next`, outside undo, with the caret kept in its sentence. */
export function versionChange(
  state: EditorState,
  next: string,
): { changes: ChangeSet; selection: EditorSelection; annotations: Annotation<boolean>[] } {
  const found = changesBetween(state.sliceDoc(), next);
  const changes = state.changes(found);
  const pushed = new Set(found.filter((c) => c.pushes).map((c) => c.from));
  const moved = (pos: number): number => changes.mapPos(pos, pushed.has(pos) ? 1 : -1);
  const { anchor, head, from, to, empty } = state.selection.main;
  // A selection never grows over words that came in at its ends: typing over it would delete them unseen.
  const end = changes.mapPos(to, -1);
  const start = Math.min(changes.mapPos(from, 1), end);
  const selection = empty ? [moved(head)] : anchor < head ? [start, end] : [end, start];
  return {
    changes,
    selection: EditorSelection.single(selection[0] ?? 0, selection[1]),
    annotations: [Transaction.addToHistory.of(false), fromVersion.of(true)],
  };
}
