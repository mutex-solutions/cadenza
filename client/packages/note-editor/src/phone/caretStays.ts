// Keeps the row of the caret in sight when the page around it changes its size.
import { EditorView } from "@codemirror/view";

/** Turning a phone and a keyboard that slides in change the size many times: this long after the last one it has settled. */
const SETTLED_MS = 100;
/** Space between the row and the edge of the page. */
const EDGE = 5;

/** The editor's own scroll goes on from the line at its top, so in a lower or narrower page the caret can end up below. */
export function caretStays(view: EditorView): () => void {
  const { scrollDOM } = view;
  let size = { width: innerWidth, height: innerHeight };
  let seen = true;
  /** 0 once the page has settled. */
  let timer = 0;
  /** Whether any of the caret's row shows, and how far to scroll until all of it does, or its top when it is taller than the page. */
  const place = (): { shows: boolean; by: number } | null => {
    const row = view.coordsAtPos(view.state.selection.main.head);
    if (!row) return null;
    const room = scrollDOM.getBoundingClientRect();
    const spare = room.height - (row.bottom - row.top);
    const edge = Math.max(0, Math.min(EDGE, spare / 2));
    const shows = row.bottom > room.top && row.top < room.bottom;
    if (row.top < room.top || spare < 0) return { shows, by: row.top - room.top - edge };
    return { shows, by: row.bottom > room.bottom ? row.bottom - room.bottom + edge : 0 };
  };
  const turning = (): boolean => timer !== 0 || innerWidth !== size.width || innerHeight !== size.height;
  // Somebody who scrolled away from the caret to read stays where they are.
  const look = (): void => {
    view.requestMeasure({
      key: look,
      // Asked again here: the page may have been turned since.
      read: () => (turning() ? seen : (place()?.shows ?? false)),
      write: (shows) => void (seen = shows),
    });
  };
  const bring = (): void => {
    timer = 0;
    if (!seen || document.activeElement !== view.contentDOM) return look();
    view.requestMeasure({
      key: bring,
      read: place,
      // The page is scrolled and the editor told nothing: a word may be half written.
      write(at) {
        if (at) scrollDOM.scrollTop += at.by;
        // So far away that its row isn't drawn.
        else if (!view.composing)
          requestAnimationFrame(() => view.dispatch({ effects: EditorView.scrollIntoView(view.state.selection.main.head) }));
      },
    });
  };
  // Also when the size is the one before: turned there and back at once, the page may have scrolled in between.
  const resized = (): void => {
    size = { width: innerWidth, height: innerHeight };
    clearTimeout(timer);
    timer = window.setTimeout(bring, SETTLED_MS);
  };
  window.addEventListener("resize", resized);
  scrollDOM.addEventListener("scroll", look);
  document.addEventListener("selectionchange", look);
  return () => {
    clearTimeout(timer);
    window.removeEventListener("resize", resized);
    scrollDOM.removeEventListener("scroll", look);
    document.removeEventListener("selectionchange", look);
  };
}
