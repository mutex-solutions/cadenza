// Wide tables scroll sideways by themselves, so they don't make the page wider than the screen. Each row is a line
// of its own and scrolls alone in the browser; this moves the rows of one table together and keeps the caret in
// view. The rows are not put in one element: CodeMirror's block wrappers lose line ends when somebody types there.
import type { Extension } from "@codemirror/state";
import { EditorView, ViewPlugin, type ViewUpdate } from "@codemirror/view";

const ROW = "md-table";
/** Pixels kept free beside the caret when a row scrolls to it. */
const ROOM = 24;

/** How far each row should be scrolled. A short row stops earlier, at its own end. */
const wanted = new WeakMap<Element, number>();

const isRow = (el: Element | null | undefined): el is Element => el?.classList.contains(ROW) === true;

/** Scrolls every row of the table that `row` is in. */
function scrollTable(row: Element, to: number): void {
  let first = row;
  while (isRow(first.previousElementSibling)) first = first.previousElementSibling;
  for (let el: Element | null = first; isRow(el); el = el.nextElementSibling) {
    wanted.set(el, to);
    el.scrollLeft = to;
  }
}

const together = ViewPlugin.fromClass(
  class {
    private readonly scrolled = (event: Event): void => {
      const row = event.target;
      if (!(row instanceof Element) || !isRow(row)) return;
      // The row is where this put it: the event is the echo of that, not a finger.
      const expected = Math.min(wanted.get(row) ?? 0, row.scrollWidth - row.clientWidth);
      if (Math.abs(row.scrollLeft - expected) >= 2) scrollTable(row, row.scrollLeft);
    };
    constructor(private readonly view: EditorView) {
      // Scroll events of an element don't bubble; they can be caught on the way down.
      view.contentDOM.addEventListener("scroll", this.scrolled, true);
    }
    update(update: ViewUpdate): void {
      if (update.docChanged || update.viewportChanged)
        update.view.requestMeasure({ key: this, read: () => null, write: () => this.newRows() });
    }
    /** Rows that were just drawn join the others of their table. */
    private newRows(): void {
      for (const row of this.view.contentDOM.getElementsByClassName(ROW)) {
        if (wanted.has(row)) continue;
        const beside = [row.previousElementSibling, row.nextElementSibling].find((el) => isRow(el) && wanted.has(el));
        if (beside) scrollTable(beside, wanted.get(beside) ?? 0);
      }
    }
    destroy(): void {
      this.view.contentDOM.removeEventListener("scroll", this.scrolled, true);
    }
  },
);

/** The editor scrolls the page to the caret, and knows nothing of a row that scrolls. */
const toCaret = EditorView.scrollHandler.of((view, { head }) => {
  // The layout can't be read right here, only in the measuring that follows.
  view.requestMeasure({
    key: ROW,
    read() {
      const { node } = view.domAtPos(head);
      const row = (node instanceof Element ? node : node.parentElement)?.closest(`.${ROW}`);
      const caret = row && view.coordsAtPos(head);
      if (!caret) return null;
      const { left, right } = row.getBoundingClientRect();
      const by = caret.left < left ? caret.left - left - ROOM : caret.right > right ? caret.right - right + ROOM : 0;
      return by === 0 ? null : { row, to: Math.max(0, row.scrollLeft + by) };
    },
    write(move) {
      if (move) scrollTable(move.row, move.to);
    },
  });
  return false;
});

export const wideTables: Extension = [together, toCaret];
