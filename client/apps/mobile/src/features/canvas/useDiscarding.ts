import { type MutableRefObject } from "react";
import { DRAFT_REQUEST_WAIT_MS, DraftHold, draftKey, type Deleted, type DraftText } from "@cadenza/app-state";
import { ApiError, type Client, PlainError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { randomBytes } from "../../native/randomBytes";
import { unsavedCanvases } from "./unsavedCanvases";

export const EMPTY: DraftText = { title: "", body: "", files: [] };

type Owner = ReturnType<typeof unsavedCanvases.owner>;

interface Saving {
  latest: MutableRefObject<DraftText>;
  dirty: MutableRefObject<boolean>;
  loaded: MutableRefObject<boolean>;
  discarding: MutableRefObject<boolean>;
  settled: () => Promise<void>;
  show: (text: DraftText, isSaved: boolean) => void;
  setStopped: (why: unknown) => void;
  failed: (e: unknown, message?: string) => void;
  shelve: () => void;
  done: () => void;
}

/** What Discard says. The undo keeps the text as that of a closed editor is, to be saved as a new draft. */
export function discarded(content: DraftText, { client, owner, hold }: { client: Client; owner: Owner; hold: DraftHold }): Deleted {
  const message = "Draft discarded";
  if (!content.title.trim() && !content.body.trim() && !content.files.length) return { message };
  // The editor of a new note stays open and goes on with its own hold.
  const next = hold.canvas ? hold : new DraftHold(client, undefined, randomBytes);
  const undo = async () => {
    if (!unsavedCanvases.keep(owner, draftKey(undefined, hold.canvas), { content, error: undefined, hold: next }))
      throw new PlainError("You signed out of this source, so the text can't come back.");
    return `“${content.title.trim() || S.libraryLater.untitledCanvas}” is back`;
  };
  return { message, undo };
}

export function useDiscarding(
  hold: DraftHold,
  saving: Saving,
  open: MutableRefObject<boolean>,
  onGone: () => void,
  back: (text: DraftText) => Deleted,
) {
  const { latest, discarding, settled, show, setStopped, loaded, dirty, failed, shelve, done } = saving;
  /** said hears that the draft went, with its Undo, also when the person left meanwhile. */
  async function discard(said: (gone: Deleted) => void) {
    if (discarding.current) return undefined;
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    // Let an active write settle before deleting, but don't start any more saves.
    discarding.current = true;
    try {
      await settled();
      // Also when the answer gets lost: it must not come back by itself.
      done();
      timer = setTimeout(() => ctl.abort(), DRAFT_REQUEST_WAIT_MS);
      await hold.discard(ctl.signal);
      onGone();
      said(back(latest.current));
      if (!open.current) return undefined;
      show(EMPTY, false);
      setStopped(undefined);
      if (hold.canvas) loaded.current = false;
      return hold.canvas;
    } catch (e) {
      if (!open.current) return undefined;
      const refused = e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408;
      if (!refused || ctl.signal.aborted) dirty.current = true;
      const outcome = refused ? S.canvas.discardRefused : S.canvas.discardUnconfirmed;
      failed(e, ctl.signal.aborted ? S.canvas.discardTimedOut : `${outcome} ${errorText(e)}`);
      return undefined;
    } finally {
      clearTimeout(timer);
      discarding.current = false;
      if (open.current) shelve();
    }
  }

  function leaveDuringDiscard() {
    if (!discarding.current) return false;
    open.current = false;
    loaded.current = false;
    return true;
  }
  return { discard, leaveDuringDiscard };
}
