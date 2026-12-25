// How the canvas editor starts: what its parts share, and loading the draft or the text that was never saved.
import { useEffect, type MutableRefObject } from "react";
import { DraftHold, draftKey, openDraft, type DraftText } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { lookElsewhere, takeUnsaved, type DraftOwner } from "./unsavedDrafts.ts";

export type DraftStatus = "loading" | "load-error" | "clean" | "restored" | "saving" | "saved" | "error" | "conflict";

/** What the editor's parts share: the text, how much of it is saved, and its hold on the server's draft. */
export interface Editing {
  /** Whose text this is (draftOwner). */
  owner: DraftOwner;
  /** Where the browser keeps it while it is not saved. */
  slot: MutableRefObject<string>;
  /** Puts it there now. */
  shelve: () => void;
  hold: MutableRefObject<DraftHold>;
  latest: MutableRefObject<DraftText>;
  /** Counts the edits. */
  revision: MutableRefObject<number>;
  /** The edits the server has. */
  savedRevision: MutableRefObject<number>;
  ready: MutableRefObject<boolean>;
  alive: MutableRefObject<boolean>;
}

export type Settle = (content: DraftText, status: DraftStatus, error?: unknown) => void;

export interface LoadContext {
  client: Client;
  artifactId?: string;
  startDraft?: string;
  attempt: number;
  editing: Editing;
  settle: Settle;
  /** Runs once text that was not saved is on the screen again, with the save still on its way. */
  onKept: (saving?: Promise<unknown>) => void;
}

/** Loads the starting point, or an unsaved snapshot for retry; a late answer is dropped. */
export function useStartingDraft({ client, artifactId, startDraft, attempt, editing, settle, onKept }: LoadContext): void {
  useEffect(() => {
    let live = true;
    const { hold, latest, revision, savedRevision, ready } = editing;
    ready.current = false;
    const show = (to: DraftHold, text: DraftText, unsaved: boolean, status: DraftStatus, error?: unknown) => {
      hold.current = to;
      latest.current = text;
      revision.current = unsaved ? 1 : 0;
      savedRevision.current = 0;
      ready.current = true;
      settle(text, status, error);
    };
    let stop = () => {};
    const start = async () => {
      // After the effect has settled, so a first run undone at once (StrictMode) takes nothing.
      await lookElsewhere();
      if (!live) return;
      const kept = takeUnsaved(editing.owner, draftKey(startDraft, artifactId), client);
      if (kept) {
        editing.slot.current = kept.slot;
        if (kept.hold.blocked) return show(kept.hold, kept.content, true, "conflict");
        show(kept.hold, kept.content, true, "error", kept.error);
        return onKept(kept.saving);
      }
      const fresh = new DraftHold(client, artifactId);
      stop = openDraft(
        fresh,
        startDraft,
        ({ text }) => show(fresh, text, false, fresh.id ? "restored" : "clean"),
        (e) => settle(latest.current, "load-error", e),
      );
    };
    void start();
    return () => {
      live = false;
      stop();
    };
  }, [client, artifactId, startDraft, attempt, editing, settle, onKept]);
}
