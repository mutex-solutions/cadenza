// Bold and italic: puts the marks around the selected words, or takes them away.
import { Annotation, type ChangeSet, type ChangeSpec, type EditorState, StateField, type TransactionSpec } from "@codemirror/state";
import { lineInfo } from "./fences.ts";
import { textStart } from "./md.ts";
import { markedWords } from "./pairs.ts";
import { holdsMark, starsAfter, starsBefore } from "./stars.ts";

type Mark = "**" | "*";
interface Press {
  mark: Mark;
  /** What takes the press back. */
  back: { changes: ChangeSet; selection: TransactionSpec["selection"] };
}

const pressed = Annotation.define<Press>();

/** The last press of Bold or Italic, as long as nothing else happened: a second one gives the text from before. */
export const lastPress = StateField.define<Press | null>({
  create: () => null,
  update: (last, tr) => tr.annotation(pressed) ?? (tr.docChanged || !tr.newSelection.eq(tr.startState.selection) ? null : last),
});

/** Lines that no mark can make bold: it would only show, or break what the line is. */
const NO_MARKS = new Set(["title", "blank", "code", "fence", "rule", "image"]);

/** Words on one line that take marks of their own, and where such marks stand already. */
interface Words {
  from: number;
  to: number;
  marks: { open: number; close: number } | null;
}

/** The marks around `from` to `to` of a line: right outside, or at the ends of the words themselves. */
function marksAround(text: string, from: number, to: number, mark: Mark, table: boolean): Words["marks"] {
  if (holdsMark(starsBefore(text, from), starsAfter(text, to), mark)) return { open: from - mark.length, close: to };
  const [start, end] = [from - starsBefore(text, from), to + starsAfter(text, to)];
  const stars = (a: number, b: number) => /^\*+$/.test(text.slice(a, b));
  const kind = mark === "**" ? "bold" : "italic";
  const own = markedWords(text, -1, table).find((m) => m.kind === kind && stars(start, m.from) && stars(m.to, end));
  return own ? { open: own.from - mark.length, close: own.to } : null;
}

/** The selected words, line by line and cell by cell, without the blanks at their ends and the signs before them. */
function selectedWords(state: EditorState, mark: Mark): Words[] {
  const { from, to } = state.selection.main;
  const found: Words[] = [];
  for (let n = state.doc.lineAt(from).number; n <= state.doc.lineAt(to).number; n++) {
    const line = state.doc.line(n);
    const { kind } = lineInfo(state, n);
    if (NO_MARKS.has(kind)) continue;
    const table = kind === "table";
    // A row has its cells, any other line is one piece.
    const pieces = table ? /(?:\\.|[^|\\])+/gs : /.+/gs;
    pieces.lastIndex = Math.max(from - line.from, table ? 0 : textStart(line.text));
    for (const part = line.text.slice(0, to - line.from); ;) {
      const piece = pieces.exec(part);
      if (!piece) break;
      // A backslash at the end breaks the line; before a mark it would make a plain star of it.
      const words = piece[0]
        .trim()
        .replace(/(?<!\\)\\$/, "")
        .trimEnd();
      if (!words || (table && /^:?-+:?$/.test(words))) continue;
      const start = piece.index + piece[0].indexOf(words);
      const end = start + words.length;
      const marks = marksAround(line.text, start, end, mark, table);
      found.push({
        from: line.from + start,
        to: line.from + end,
        marks: marks && { open: line.from + marks.open, close: line.from + marks.close },
      });
    }
  }
  return found;
}

function press(state: EditorState, mark: Mark, changes: ChangeSpec, selection: (done: ChangeSet) => Press["back"]["selection"]) {
  const done = state.changes(changes);
  const back = { changes: done.invert(state.doc), selection: state.selection };
  return { changes: done, selection: selection(done), annotations: pressed.of({ mark, back }), userEvent: "input" };
}

/**
 * Puts "**" or "*" around the selected words, or takes the marks away when all of them have them. Each line gets its
 * own: marks that reach over lines are stars to the reader where a list or a new paragraph begins. The title takes none.
 */
export function wrap(state: EditorState, mark: Mark): TransactionSpec {
  const { from, to, anchor, head, empty } = state.selection.main;
  const line = state.doc.lineAt(from);
  if (lineInfo(state, line.number).kind === "title") return {};
  const last = state.field(lastPress);
  if (last?.mark === mark) return press(state, mark, last.back.changes, () => last.back.selection);
  const size = mark.length;
  if (empty && !holdsMark(starsBefore(line.text, from - line.from), starsAfter(line.text, from - line.from), mark)) {
    return press(state, mark, { from, insert: mark + mark }, () => ({ anchor: from + size }));
  }
  const words = empty ? [{ from, to, marks: { open: from - size, close: to } }] : selectedWords(state, mark);
  const [first, end] = [words[0], words.at(-1)];
  if (!first || !end) return {};
  const changes = words.every((w) => w.marks)
    ? words.flatMap(({ marks }) => (marks ? [marks.open, marks.close].map((at) => ({ from: at, to: at + size })) : []))
    : words.flatMap((w) => (w.marks ? [] : [w.from, w.to].map((at) => ({ from: at, insert: mark }))));
  return press(state, mark, changes, (done) => {
    const [start, stop] = [done.mapPos(first.from, 1), done.mapPos(end.to, -1)];
    return anchor <= head ? { anchor: start, head: stop } : { anchor: stop, head: start };
  });
}
