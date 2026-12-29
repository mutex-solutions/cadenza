// What the caret or the selection stands in, for the toolbar's buttons. It is asked at every key and every move, so
// each reading is one walk along the line.
import type { EditorState } from "@codemirror/state";
import { lineInfo } from "./fences.ts";
import type { LineInfo } from "./md.ts";
import { markedWords } from "./pairs.ts";
import { holdsMark, starsAfter, starsBefore } from "./stars.ts";
import type { NoteSelection } from "./types.ts";

/** Whether `start` to `end` of a line stands in bold and in italic words, or a caret where they are to come: "**|**". */
function marksOn(text: string, info: LineInfo, start: number, end: number): { bold: boolean; italic: boolean } {
  const { kind } = info;
  const [first, last] = [start - starsBefore(text, start), end + starsAfter(text, end)];
  if (kind === "title" || kind === "code" || kind === "fence") return { bold: false, italic: false };
  if (kind === "rule") {
    // "*|**" is a line across, "**|**" waits for bold words.
    const waits = (mark: "**" | "*") => start === end && holdsMark(start - first, last - end, mark);
    return { bold: waits("**"), italic: waits("*") };
  }
  let marked = markedWords(text, -1, kind === "table");
  // A caret among stars that hold no words yet: they are read as if the words were there.
  const holds = (at: number) => at >= first && at <= last;
  if (first < start && start === end && end < last && !marked.some((m) => holds(m.from) || holds(m.to))) {
    marked = markedWords(text, start, kind === "table");
  }
  const around = marked.filter((m) => m.from <= start && end <= m.to);
  return { bold: around.some((m) => m.kind === "bold"), italic: around.some((m) => m.kind === "italic") };
}

export function selectionHere(state: EditorState): NoteSelection {
  const { from, to, head } = state.selection.main;
  const line = state.doc.lineAt(head);
  const info = lineInfo(state, line.number);
  const oneLine = from >= line.from && to <= line.to;
  return {
    from,
    to,
    task: info.task ? (info.task.checked ? "done" : "open") : null,
    ...(oneLine ? marksOn(line.text, info, from - line.from, to - line.from) : { bold: false, italic: false }),
  };
}
