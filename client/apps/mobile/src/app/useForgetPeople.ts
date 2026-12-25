// When a person leaves a source of this phone (signed out, their session ended, the source or account was removed, or
// someone else signed in), what the phone shows of them outside that source's own files goes too: their rows in
// Recently viewed and the notifications still on the screen, and unless their sign-in only ended (they may come back) the
// answers they hadn't sent, canvas text that was not saved and their notes. It fails when the notes stay on the phone.
import { useEffect, useRef } from "react";
import { forgetPerson, type RecentStore } from "@cadenza/app-state";
import { unsent } from "../lib/unsent";
import type { SourceStore } from "../lib/sourceStore";
import { clearNotifications } from "../native/badge";
import { forgetUnsavedCanvases } from "../features/canvas/unsavedCanvases";
import { notes } from "../features/note/notes";
import type { SourceConn } from "./connections";

export function useForgetPeople(store: Pick<SourceStore, "onLeft">, conns: Record<string, SourceConn>, recent: RecentStore): void {
  const latest = useRef(conns);
  latest.current = conns;
  useEffect(
    () =>
      store.onLeft(async (id, ended) => {
        const others = Object.values(latest.current).some((c) => c.signedIn && c.source.id !== id);
        forgetPerson(recent, id, others);
        clearNotifications();
        if (ended) return;
        await Promise.all([unsent.forget(id), forgetUnsavedCanvases(id), notes.forget(id)]);
      }),
    [store, recent],
  );
}
