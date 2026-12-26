// Find and replace, loaded the first time it is asked for.
import { noteEditor } from "@cadenza/strings/noteEditor";
import { closeSearchPanel, findNext, findPrevious, openSearchPanel, search } from "@codemirror/search";
import { EditorState, type Extension } from "@codemirror/state";
import { keymap } from "@codemirror/view";

const W = noteEditor;

export const find: Extension = [
  search({ top: true }),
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
