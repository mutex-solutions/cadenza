import { useCallback, useEffect } from "react";
import type { SourcesLibraryStore } from "@cadenza/app-state";
import type { DeviceRegistration } from "../lib/pushRegistration";
import type { SourceStore } from "../lib/sourceStore";
import { dismissAsked, setAppBadge } from "../native/badge";
import { badgeFor, unheard } from "./badge";
import type { SourceConn } from "./connections";

type Registrations = Pick<SourceStore, "getDevice">;

const registrations = (store: Registrations, ids: string[]) => Promise.all(ids.map((id) => store.getDevice(id).catch(() => null)));

/** Whether this source's pushes may come through the relay under a name this phone has not saved. */
const unnamed = (r: DeviceRegistration | null) => !!r && !r.relayServer && (r.route ?? "relay") === "relay";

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
    if (waiting.some((r) => r?.relayServer === server)) return false;
    return heard.some((r) => r?.relayServer === server) || !waiting.some(unnamed);
  };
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
  useEffect(() => {
    const ids = signedIn(conns);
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
      if (total === null) return;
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
      void registrations(store, ids).then((all) => {
        const others = ids.filter((_, i) => all[i]?.relayServer !== server);
        const { allLibs } = library.getState();
        // The sender may not have heard yet what the others have. When it is none of these, only its own number is known.
        const known = others.length < ids.length ? (badgeFor(allLibs.filter((l) => others.includes(l.source.id))) ?? 0) : 0;
        if (n === 0) dismissAsked((s) => !s || s === server);
        setAppBadge(Math.max(n, known), () => false);
      });
    },
    [conns, library, store],
  );
}

const signedIn = (conns: Record<string, SourceConn>) => Object.keys(conns).filter((id) => conns[id]?.signedIn);
