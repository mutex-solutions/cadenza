import { useCallback, useEffect, useRef } from "react";
import type { SourcesLibraryStore } from "@cadenza/app-state";
import type { SourceStore } from "../lib/sourceStore";
import { dismissAsked, setAppBadge } from "../native/badge";
import { badgeFor, registeredAs, unheard, unnamed } from "./badge";
import type { SourceConn } from "./connections";

type Registrations = Pick<SourceStore, "getDevice">;

const registrations = (store: Registrations, ids: string[]) => Promise.all(ids.map((id) => store.getDevice(id).catch(() => null)));

/** Which servers' questions are over at a total of 0: all but those of the open sources, which have not said so yet. */
async function overFor(store: Registrations, ids: string[], open: string[]): Promise<(server: string | undefined) => boolean> {
  const [heard, waiting] = await Promise.all([
    registrations(
      store,
      ids.filter((id) => !open.includes(id)),
    ),
    registrations(store, open),
  ]);
  return (server) => {
    if (!server) return true;
    if (waiting.some((r) => registeredAs(r, server))) return false;
    return heard.some((r) => registeredAs(r, server)) || !waiting.some(unnamed);
  };
}

/**
 * What needs you on the sources that didn't send a push of this server. When several may have sent it, as their names are
 * not known yet, the most it can be: no question is lost, and the next count puts it right. 0 when none of them sent it.
 */
async function onOthers(store: Registrations, library: SourcesLibraryStore, ids: string[], server: string) {
  const all = await registrations(store, ids);
  const named = ids.filter((_, i) => registeredAs(all[i], server));
  const maybe = ids.filter((_, i) => unnamed(all[i] ?? null)).map((id) => [id]);
  const { allLibs } = library.getState();
  const without = (senders: string[]) => badgeFor(allLibs.filter((l) => ids.includes(l.source.id) && !senders.includes(l.source.id))) ?? 0;
  const known = Math.max(0, ...(named.length ? [named] : maybe).map(without));
  const fromSender = (s: string | undefined) => !s || s === server || all.some((r) => registeredAs(r, server) && registeredAs(r, s));
  return { known, fromSender };
}

/**
 * Keeps the app icon's badge the sum of what needs you on every source: with each count that comes in, as a push that
 * came while the app was closed may have set another. Returns what to do with the number a push brings.
 */
export function useAppBadge(
  conns: Record<string, SourceConn>,
  library: SourcesLibraryStore,
  store: Registrations,
): (n: number, server: string | undefined) => void {
  /** Who was signed in, and whether somebody left whose part may still be in the number. */
  const people = useRef({ ids: [] as string[], left: false });
  useEffect(() => {
    const ids = signedIn(conns);
    people.current = { ids, left: people.current.left || people.current.ids.some((id) => !ids.includes(id)) };
    let counted: unknown[] = [];
    let last: number | null = null;
    let open: string[] = [];
    const show = () => {
      const { allLibs } = library.getState();
      const counts = allLibs.map((l) => l.counts);
      if (counts.length === counted.length && counts.every((c, i) => c === counted[i])) return;
      counted = counts;
      const total = badgeFor(allLibs);
      const were = open;
      open = unheard(allLibs, ids);
      const news = total !== last || were.some((id) => !open.includes(id));
      last = total;
      if (total === null) {
        // None of the others could say what it has: the number there may be of the one who left.
        const tried = ids.length > 0 && ids.every((id) => allLibs.some((l) => l.source.id === id));
        if (!people.current.left || !tried) return;
        people.current.left = false;
        return setAppBadge(0, () => false);
      }
      people.current.left = false;
      // The same 0 once more says nothing about a question that came since.
      if (total > 0 || !news) return setAppBadge(total, () => false);
      if (open.length === 0) return setAppBadge(0);
      setAppBadge(0, () => false);
      void overFor(store, ids, open).then(dismissAsked);
    };
    show();
    return library.subscribe(show);
  }, [conns, library, store]);

  return useCallback(
    (n, server) => {
      const ids = signedIn(conns);
      if (!server || ids.length < 2) return setAppBadge(n);
      // The sender may not have heard yet what the others have.
      void onOthers(store, library, ids, server).then(({ known, fromSender }) => {
        if (n === 0) dismissAsked(fromSender);
        setAppBadge(Math.max(n, known), () => false);
      });
    },
    [conns, library, store],
  );
}

const signedIn = (conns: Record<string, SourceConn>) => Object.keys(conns).filter((id) => conns[id]?.signedIn);
