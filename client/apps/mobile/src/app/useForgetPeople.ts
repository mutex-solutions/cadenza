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
import { registeredAs, unnamed } from "./badge";
import type { SourceConn } from "./connections";

type Store = Pick<SourceStore, "onLeft" | "getDevice" | "sameAccount">;

/**
 * Takes the notifications off the screen when somebody leaves the source id. Those of another source still signed in
 * stay; one that names no server goes, as it may be theirs. A registration from an earlier version doesn't say what its
 * server is called there: the others tell then whose it is.
 */
async function forgetNotifications(store: Store, id: string, others: string[]): Promise<void> {
  if (others.length === 0) return clearNotifications();
  const device = (s: string) => store.getDevice(s).catch(() => null);
  const same = (s: string) => store.sameAccount(id, s).catch(() => false);
  const [theirs, rest, twins] = await Promise.all([device(id), Promise.all(others.map(device)), Promise.all(others.map(same))]);
  const known = theirs?.relayServer;
  clearNotifications((server) => {
    // Two addresses of one server can't be told apart.
    if (!server || registeredAs(theirs, server)) return false;
    if (rest.some((r) => registeredAs(r, server))) return !!known || !rest.some((r, i) => registeredAs(r, server) && twins[i]);
    return !!known && rest.some(unnamed);
  });
}

export function useForgetPeople(store: Store, conns: Record<string, SourceConn>, recent: RecentStore): void {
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
