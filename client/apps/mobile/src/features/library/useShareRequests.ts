import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { newestOnly, personLabel, retryDelay, serverHas, shareAnswerLine, shareEvent, shareRequests } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { ApiError } from "@cadenza/app-transport";
import { errorText } from "../../context";

/** Something shared with you, and the source it is on. */
export interface ReceivedShare {
  sourceId: string;
  sourceName: string;
  item: SharedItem;
}

/** What a request card can do on its source. */
export interface ShareActions {
  /** The request's title, shown only when asked. */
  title: (id: string) => Promise<string>;
  /** Answers a request, then says what happened with Undo. */
  decide: (item: SharedItem, decision: string, shownTitle?: string) => Promise<void>;
}

type Conns = NonNullable<ReturnType<typeof useShell>["sources"]["conns"]>;

/** Shows a request's title, and answers it, on the source it came from. */
function useShareActions(conns: Conns, load: (id: string) => Promise<void>, setError: (id: string, text: string) => void) {
  const { toast } = useShell();
  return useCallback(
    (id: string): ShareActions => ({
      title: async (shareId) => {
        const client = conns[id]?.client;
        if (!client) return "";
        return (await client.call("shared-title", { params: { id: shareId } })).title;
      },
      decide: async (item, decision, shownTitle) => {
        const client = conns[id]?.client;
        if (!client) return;
        const out = await client.call("shared-decide", { params: { id: item.id }, body: { decision } });
        await load(id);
        toast(shareAnswerLine({ ...out, title: out.title ?? shownTitle }, decision), () => {
          client.call("shared-undo", { params: { id: item.id } }).then(
            () => load(id),
            (err: unknown) => setError(id, errorText(err)),
          );
        });
      },
    }),
    [conns, load, toast, setError],
  );
}

/**
 * The share requests on every signed-in source, loaded with the library, on pull and on each share event, and again
 * by itself after a source could not be reached. The same answer says who sent what you accepted.
 */
export function useShareRequests() {
  const { sources } = useShell();
  const conns = useMemo(() => sources.conns ?? {}, [sources.conns]);
  const [bySource, setBySource] = useState<Record<string, SharedItem[]>>({});
  /** What went wrong, by source: one source answering says nothing about another. */
  const [errors, setErrors] = useState<Record<string, string>>({});
  const setError = useCallback((id: string, text: string) => setErrors((m) => ((m[id] ?? "") === text ? m : { ...m, [id]: text })), []);
  const retries = useRef(new Map<string, { tries: number; timer: ReturnType<typeof setTimeout> }>()).current;

  /** The connections on screen; null once the screen is gone, so an answer that comes later starts no retry. */
  const current = useRef<typeof conns | null>(null);
  useEffect(() => {
    current.current = conns;
    return () => {
      current.current = null;
      retries.forEach((r) => clearTimeout(r.timer));
      retries.clear();
    };
  }, [conns, retries]);

  const [ask] = useState(newestOnly);
  const load = useCallback(
    async (id: string) => {
      const conn = conns[id];
      if (!conn?.signedIn) return;
      const newest = ask(id);
      const tries = retries.get(id)?.tries ?? 0;
      clearTimeout(retries.get(id)?.timer);
      try {
        // Public pages only from a server that has all of it: they can then be reported and removed as a copy can.
        const pages = await serverHas(conn.client, "give");
        const r = await conn.client.call("shared", { query: pages ? { pages } : {} });
        if (!newest()) return;
        setBySource((m) => ({ ...m, [id]: r.items }));
        setError(id, "");
        retries.delete(id);
      } catch (err) {
        if (!newest()) return;
        setError(id, errorText(err));
        if (!(err instanceof ApiError && err.offline) || current.current !== conns) return;
        clearTimeout(retries.get(id)?.timer);
        retries.set(id, { tries: tries + 1, timer: setTimeout(() => void load(id), retryDelay(tries)) });
      }
    },
    [conns, retries, setError, ask],
  );
  const reload = useCallback(() => Object.keys(conns).forEach((id) => void load(id)), [conns, load]);

  useEffect(() => {
    reload();
    return sources.onChange?.((id, kind) => {
      if (!kind || shareEvent(kind)) void load(id);
    });
  }, [reload, load, sources]);

  const actions = useShareActions(conns, load, setError);

  const listed = (pick: (items: SharedItem[]) => SharedItem[]): ReceivedShare[] =>
    (sources.list ?? []).flatMap((s) => pick(bySource[s.id] ?? []).map((item) => ({ sourceId: s.id, sourceName: s.name, item })));
  const requests = listed(shareRequests);
  /** The public pages you were told about and took: the library's rows are copies only. */
  const pages = listed((items) => items.filter((i) => i.what === "page" && i.state === "accepted"));
  /** Who sent each shared artifact, by "source/id". */
  const senders = useMemo(
    () => Object.fromEntries(Object.entries(bySource).flatMap(([id, items]) => items.map((i) => [`${id}/${i.id}`, personLabel(i.from)]))),
    [bySource],
  );
  const error = Object.entries(errors).find(([id, text]) => text && conns[id]?.signedIn)?.[1] ?? "";
  return { requests, pages, senders, error, load, reload, actions };
}
