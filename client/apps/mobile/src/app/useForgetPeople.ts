// When a person leaves a source of this phone (signed out, their session ended, the source or account was removed, or
// someone else signed in), what the phone shows of them outside that source's own files goes too: their rows in
// Recently viewed and their notifications still on the screen, and unless their sign-in only ended (they may come back) the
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

/**
 * Takes the notifications off the screen when somebody leaves the source id. Those that name the server of another source
 * still signed in stay; one that names none goes, as it may be theirs.
 */
async function forgetNotifications(store: Pick<SourceStore, "getDevice">, id: string, others: string[]): Promise<void> {
  if (others.length === 0) return clearNotifications();
  const relayServer = (s: string) =>
    store.getDevice(s).then(
      (d) => d?.relayServer,
      () => undefined,
    );
  const [theirs, ...rest] = await Promise.all([id, ...others].map(relayServer));
  // Two addresses of one server can't be told apart.
  clearNotifications((server) => !!server && server !== theirs && rest.includes(server));
}

export function useForgetPeople(
  store: Pick<SourceStore, "onLeft" | "getDevice">,
  conns: Record<string, SourceConn>,
  recent: RecentStore,
): void {
  const latest = useRef(conns);
  latest.current = conns;
  useEffect(
    () =>
      store.onLeft(async (id, ended, replaced) => {
        const signedIn = Object.values(latest.current).flatMap((c) => (c.signedIn && c.source.id !== id ? [c.source.id] : []));
        const others = signedIn.length > 0;
        forgetPerson(recent, id, others);
        void forgetNotifications(store, id, signedIn);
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
