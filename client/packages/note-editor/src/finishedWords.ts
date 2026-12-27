// A keyboard that composes words can hand one over in a single finished piece: it starts, puts the word in and ends
// at once. In Firefox CodeMirror 6.44.3 reads the page only after the end and no longer knows that the word was a new
// one, and its history joins the rest of a composed word to the step before it, however old: one Undo then took back
// everything since the page was opened. Here the first change after each start says that it starts a word.
import { type Extension, Prec } from "@codemirror/state";
import { EditorView } from "@codemirror/view";

export function finishedWords(): Extension {
  let starts = false;
  return [
    EditorView.domEventHandlers({
      compositionstart: () => {
        starts = true;
        return false;
      },
    }),
    // Last, so that Vim and the rest see the text first.
    Prec.lowest(
      EditorView.inputHandler.of((view, _from, _to, _text, insert) => {
        if (!starts) return false;
        starts = false;
        const tr = insert();
        if (!tr.isUserEvent("input.type.compose") || tr.isUserEvent("input.type.compose.start")) view.dispatch(tr);
        else
          view.dispatch({
            changes: tr.changes,
            selection: tr.newSelection,
            effects: tr.effects,
            userEvent: "input.type.compose.start",
            scrollIntoView: true,
          });
        return true;
      }),
    ),
  ];
}
