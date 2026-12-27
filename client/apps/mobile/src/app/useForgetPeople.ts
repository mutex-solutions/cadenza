// When a person leaves a source of this phone (signed out, their session ended, the source or account was removed, or
// someone else signed in), what the phone shows of them outside that source's own files goes too: their rows in
// Recently viewed and the notifications still on the screen, and unless their sign-in only ended (they may come back) the
// answers they hadn't sent with the files attached to them, canvas text that was not saved and their notes. Once nobody
// is signed in, or someone else signs in, so do their choices of how new notes start and the notice about it they saw.
// It fails when the files, the notes or those choices stay on the phone.
import { useEffect, useRef } from "react";
import { forgetPerson, type RecentStore } from "@cadenza/app-state";
import { unsent } from "../lib/unsent";
import type { SourceStore } from "../lib/sourceStore";
import { clearNotifications } from "../native/badge";
import { heldFiles } from "../native/heldFiles";
import { forgetUnsavedCanvases } from "../features/canvas/unsavedCanvases";
import { notes } from "../features/note/notes";
import { notePrefs } from "../native/notePrefs";
import type { SourceConn } from "./connections";

export function useForgetPeople(store: Pick<SourceStore, "onLeft">, conns: Record<string, SourceConn>, recent: RecentStore): void {
  const latest = useRef(conns);
  latest.current = conns;
  useEffect(
    () =>
      store.onLeft(async (id, ended, replaced) => {
        const others = Object.values(latest.current).some((c) => c.signedIn && c.source.id !== id);
        forgetPerson(recent, id, others);
        clearNotifications();
        if (ended) return;
        // The words first: what is being kept for them just now is then dropped again.
        const words = unsent.forget(id);
        const files = async () => heldFiles.forget(id);
        const choices = !others || replaced ? notePrefs.forget() : undefined;
        await Promise.all([words, files(), forgetUnsavedCanvases(id), notes.forget(id), choices]);
      }),
    [store, recent],
  );
}
