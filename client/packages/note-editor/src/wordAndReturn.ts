// A keyboard on Android can put another word in and press Return before the page is drawn again. Without EditContext
// (Chrome before 126) CodeMirror 6.44.3 reads both from the page as one change. Chrome writes two line breaks for a
// Return at the end of a line, and CodeMirror leaves one out only when nothing else changed: with a new word before
// them both stayed, and a list did not go on. Here the word goes in and Return does what it does alone, as one step.
import type { Extension } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { listReturn } from "./keys.ts";

const ANDROID = /Android\b/.test(globalThis.navigator?.userAgent ?? "");

export function wordAndReturn(): Extension {
  if (!ANDROID) return [];
  let returned = false;
  return [
    EditorView.domEventHandlers({
      beforeinput(event) {
        returned = event.inputType === "insertLineBreak" || event.inputType === "insertParagraph";
        return false;
      },
    }),
    EditorView.inputHandler.of((view, from, to, text, insert) => {
      const { state } = view;
      // With EditContext every piece of text comes alone and without an event before it: a Return from long ago says
      // nothing about it.
      if ((view.contentDOM as HTMLElement & { editContext?: object | null }).editContext) return false;
      if (!returned || !text.endsWith("\n") || !state.selection.main.empty) return false;
      // Return alone: the editor's keys have seen it already.
      if (from === to && !/[^\n]/.test(text)) return false;
      // The caret stands before the break that Chrome added, and after the one that was asked for.
      const added = text.endsWith("\n\n") && insert().newSelection.main.head === from + text.length - 1;
      const before = text.slice(0, added ? -2 : -1);
      const word = state.update({
        changes: { from, to, insert: state.toText(before) },
        selection: { anchor: from + before.length },
      });
      const next = word.state.update(listReturn(word.state) ?? word.state.replaceSelection("\n"));
      view.dispatch({
        changes: word.changes.compose(next.changes),
        selection: next.newSelection,
        userEvent: "input.type",
        scrollIntoView: true,
      });
      return true;
    }),
  ];
}
