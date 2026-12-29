// The way back after a note without a version was deleted on its page. The words are kept in this browser first, as those
// of a closed page are, so they also come back while the server is away.
import { isRefused, NoteHold, noteStatusWords, type Deleted, type DraftText } from "@cadenza/app-state";
import { PlainError, type Client } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { forgottenMark, keepUnsentNote, noteLeft, unsentNote } from "../../../app/keptNotes.ts";
import { words } from "../../../app/unsentStore.ts";
import { signInAt, unsavedKept } from "../../../app/unsentWords.ts";
import { inNote } from "../drawing/keptInNote.ts";
import { claim, noteKey, send, untilForgotten, type KeptNote } from "./noteSending.ts";
import { editorId } from "./noteStart.ts";

/** What went, and whose it was. */
export interface GoneNote {
  text: DraftText;
  /** The ids the note had: a drawing that is not in it yet waits under one of them. */
  ids: string[];
  mark: string;
  owner?: string;
}

/** Who could read the note later isn't known any more, so it comes back for the person only, as a draft's row does. */
export function undoable(client: Client, scope: string, { text, ids, mark, owner }: GoneNote): Deleted {
  const name = `“${text.title.trim() || S.libraryLater.untitledCanvas}”`;
  // One note for every try, so a second one after a lost answer can't make two.
  const hold = new NoteHold(untilForgotten(client, scope, mark), { onlyYou: true });
  const kept: KeptNote = { text, state: hold.snapshot() };
  const editor = editorId();
  const back = `${name} is back, for only you`;
  const undo = async () => {
    if (forgottenMark(scope) !== mark) throw new PlainError("You signed out of this source, so the text can't come back.");
    const release = await claim(editor);
    try {
      if (!keepUnsentNote(editor, { scope, note: noteKey(kept.state), kept, at: Date.now(), ...(owner && { owner }) }, mark)) {
        // No room in this browser: only the server can take it.
        await hold.save(text);
        await hold.keep();
      } else
        await send(client, scope, editor).catch((e: unknown) => {
          if (isRefused(e)) throw e;
        });
      for (const id of ids) moveDrawing(scope, inNote(id), inNote(kept.state.newId), mark);
    } finally {
      release?.();
    }
    if (!unsentNote(scope, editor)) return back;
    // The app sends it as soon as the server is there.
    noteLeft();
    return `${name} is back. ${noteStatusWords.inBrowser}.`;
  };
  return { message: `Deleted ${name}`, undo };
}

function moveDrawing(scope: string, from: string, to: string, mark: string): void {
  const drawing = words.read(scope, "drawing", from);
  if (drawing === null || !words.keep(scope, "drawing", to, drawing, signInAt(mark))) return;
  words.drop(scope, "drawing", from);
  unsavedKept();
}
