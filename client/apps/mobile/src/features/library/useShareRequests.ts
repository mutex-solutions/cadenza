import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  canUndoAnswer,
  givenLine,
  heardHas,
  newestOnly,
  ofSignedIn,
  personLabel,
  receivedItems,
  retryDelay,
  shareAnswerLine,
  shareEvent,
  shareRequests,
  unanswered,
} from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import type { Client } from "@cadenza/app-transport";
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
  /** Answers a request, then says what happened with Undo. as: your @name, which an accept shows to the others. */
  decide: (item: SharedItem, decision: string, shownTitle?: string, as?: string) => Promise<void>;
  /** The source the request came from. */
  client?: Client;
}

type Conns = NonNullable<ReturnType<typeof useShell>["sources"]["conns"]>;

/** Shows a request's title, and answers it, on the source it came from. */
function useShareActions(conns: Conns, load: (id: string) => Promise<void>, setError: (id: string, text: string) => void) {
  const { toast, sources } = useShell();
  const { library } = sources;
  return useCallback(
    (id: string): ShareActions => ({
      client: conns[id]?.client,
      title: async (shareId) => {
        const client = conns[id]?.client;
        if (!client) return "";
        return (await client.call("shared-title", { params: { id: shareId } })).title;
      },
      decide: async (item, decision, shownTitle, as) => {
        const client = conns[id]?.client;
        if (!client) return;
        const out = await client.call("shared-decide", { params: { id: item.id }, body: { decision, as } });
        // The library shows it at once, not when it next asks for changes.
        if (out.state === "accepted") library.returned(id, item.id);
        await load(id);
        const undo = () => {
          client.call("shared-undo", { params: { id: item.id } }).then(
            () => load(id),
            (err: unknown) => setError(id, errorText(err)),
          );
        };
        toast(shareAnswerLine({ ...out, title: out.title ?? shownTitle }, decision), canUndoAnswer(item, decision) ? undo : undefined);
      },
    }),
    [conns, load, toast, setError, library],
  );
}

/**
 * The share requests on every signed-in source, loaded with the library, on pull and on each share event, and again
 * by itself after a source could not be reached. The same answer says who sent what you accepted. What a source sent
 * goes when its sign-in ends, and an answer that comes after that is dropped.
 */
export function useShareRequests() {
  const { sources } = useShell();
  const conns = useMemo(() => sources.conns ?? {}, [sources.conns]);
  const [held, setHeld] = useState<Record<string, SharedItem[]>>({});
  /** What went wrong, by source: one source answering says nothing about another. */
  const [errors, setErrors] = useState<Record<string, string>>({});
  const setError = useCallback((id: string, text: string) => setErrors((m) => ((m[id] ?? "") === text ? m : { ...m, [id]: text })), []);
  const retries = useRef(new Map<string, { tries: number; timer: ReturnType<typeof setTimeout> }>()).current;

  const bySource = useMemo(() => ofSignedIn(held, conns), [held, conns]);

  /** The connections there are now; null once the screen is gone. */
  const current = useRef<typeof conns | null>(null);
  useEffect(() => {
    current.current = conns;
    // Now, not only out of sight: whoever signs in there next must not see them.
    setHeld((m) => ofSignedIn(m, conns));
    setErrors((m) => ofSignedIn(m, conns));
    return () => {
      current.current = null;
      retries.forEach((r) => clearTimeout(r.timer));
      retries.clear();
    };
  }, [conns, retries]);

  const [ask] = useState(newestOnly);
  const load = useCallback(
    async (id: string) => {
      const conn = current.current?.[id];
      if (!conn?.signedIn) return;
      const newest = ask(id);
      const counts = () => newest() && current.current?.[id]?.client === conn.client;
      const tries = retries.get(id)?.tries ?? 0;
      clearTimeout(retries.get(id)?.timer);
      try {
        const items = await receivedItems(conn.client);
        if (!counts()) return;
        setHeld((m) => ({ ...m, [id]: items }));
        setError(id, "");
        retries.delete(id);
      } catch (err) {
        if (!counts()) return;
        setError(id, errorText(err));
        if (!unanswered(err)) return;
        clearTimeout(retries.get(id)?.timer);
        retries.set(id, { tries: tries + 1, timer: setTimeout(() => void load(id), retryDelay(tries)) });
      }
    },
    [retries, setError, ask],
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
  const senders = useSenders(bySource, conns);
  const error = Object.entries(errors).find(([id, text]) => text && conns[id]?.signedIn)?.[1] ?? "";
  return { requests, pages, senders, error, load, reload, actions };
}

/** "From Long" for each copy, by "source/id"; "Copy from Long · version 1" where there are artifacts themselves too. */
function useSenders(bySource: Record<string, SharedItem[]>, conns: Conns) {
  return useMemo(
    () =>
      Object.fromEntries(
        Object.entries(bySource).flatMap(([id, items]) => {
          const client = conns[id]?.client;
          const many = !!client && heardHas(client, "share");
          return items
            .filter((i) => i.what !== "original")
            .map((i) => [`${id}/${i.id}`, many ? givenLine(i) : `From ${personLabel(i.from)}`]);
        }),
      ),
    [bySource, conns],
  );
}
