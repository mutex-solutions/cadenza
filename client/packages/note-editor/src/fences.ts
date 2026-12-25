// What each line is, given the code fence open before it: the one thing a line cannot know by itself.
import { type EditorState, StateField } from "@codemirror/state";
import { noteConfig } from "./config.ts";
import { type LineInfo, fenceAfter, scanLine } from "./md.ts";

function openFences(state: EditorState): string[] {
  const title = state.facet(noteConfig).titleLine;
  const out: string[] = [];
  let open = "";
  for (let n = 1; n <= state.doc.lines; n++) {
    out.push(open);
    if (n > 1 || !title) open = fenceAfter(state.doc.line(n).text, open);
  }
  return out;
}

export const fences = StateField.define<string[]>({
  create: (state) => openFences(state),
  update: (value, tr) => (tr.docChanged ? openFences(tr.state) : value),
});

/** What line `n` (from 1) is. */
export function lineInfo(state: EditorState, n: number): LineInfo {
  if (n === 1 && state.facet(noteConfig).titleLine) return { kind: "title", spans: [] };
  return scanLine(state.doc.line(n).text, state.field(fences)[n - 1] ?? "");
}
