// Find and replace, loaded the first time it is asked for.
import { noteEditor } from "@cadenza/strings/noteEditor";
import { closeSearchPanel, findNext, findPrevious, openSearchPanel, search, searchPanelOpen } from "@codemirror/search";
import { EditorState, type Extension } from "@codemirror/state";
import { EditorView, ViewPlugin, type ViewUpdate, keymap } from "@codemirror/view";

const W = noteEditor;

/**
 * Brings the match back into sight in an editor that scrolls by itself, the phone's: a press on Next takes the keyboard
 * away and the page grows under the match, and a jump to lines not drawn since the phone was turned goes by their old
 * heights. An editor as tall as its text (the web app's) is left alone.
 */
const matchStays = ViewPlugin.define((view) => {
  const again = () => {
    const { scrollHeight, clientHeight } = view.scrollDOM;
    const { main } = view.state.selection;
    if (main.empty || scrollHeight <= clientHeight || view.composing || !searchPanelOpen(view.state)) return;
    view.dispatch({ effects: EditorView.scrollIntoView(main) });
  };
  window.addEventListener("resize", again);
  return {
    update(update: ViewUpdate) {
      const jumped = update.transactions.some((tr) => tr.isUserEvent("select.search") || tr.isUserEvent("input.replace"));
      // The first frame makes the jump and measures the lines there.
      if (jumped) requestAnimationFrame(() => requestAnimationFrame(again));
    },
    destroy: () => window.removeEventListener("resize", again),
  };
});

export const find: Extension = [
  search({ top: true }),
  matchStays,
  EditorState.phrases.of({
    Find: W.find,
    Replace: W.replace,
    next: W.next,
    previous: W.previous,
    "match case": W.matchCase,
    replace: W.replace,
    "replace all": W.replaceAll,
    close: W.close,
  }),
  keymap.of([
    { key: "Mod-g", run: findNext, shift: findPrevious, preventDefault: true },
    { key: "F3", run: findNext, shift: findPrevious, preventDefault: true },
    { key: "Escape", run: closeSearchPanel, scope: "editor search-panel" },
  ]),
];

export { openSearchPanel as openFind };
