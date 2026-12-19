import { useCallback, useEffect, useMemo, useState } from "react";
import { shareAnswerLine, shareEvent, shareRequests } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";

/** A share request and the source it waits on. */
interface PendingShare {
  sourceId: string;
  sourceName: string;
  item: SharedItem;
}

/** What a request card can do on its source. */
export interface ShareActions {
  /** The request's title, shown only when asked (R60). */
  title: (id: string) => Promise<string>;
  /** Answers a request, then says what happened with Undo (R61). */
  decide: (item: SharedItem, decision: string, shownTitle?: string) => Promise<void>;
}

/**
 * The share requests on every signed-in source (R60–R62): loaded with the
 * library, again on pull and on each share event. Requests never push;
 * this is the quiet list.
 */
export function useShareRequests() {
  const { sources, toast } = useShell();
  const conns = useMemo(() => sources.conns ?? {}, [sources.conns]);
  const [bySource, setBySource] = useState<Record<string, SharedItem[]>>({});
  const [error, setError] = useState("");

  const load = useCallback(
    async (id: string) => {
      const conn = conns[id];
      if (!conn?.signedIn) return;
      try {
        const r = await conn.client.call("shared", { query: {} });
        setBySource((m) => ({ ...m, [id]: shareRequests(r.items) }));
        setError("");
      } catch (err) {
        setError(errorText(err));
      }
    },
    [conns],
  );
  const reload = useCallback(() => Object.keys(conns).forEach((id) => void load(id)), [conns, load]);

  useEffect(() => {
    reload();
    return sources.onChange?.((id, kind) => {
      if (shareEvent(kind)) void load(id);
    });
  }, [reload, load, sources]);

  const actions = useCallback(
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
            (err: unknown) => setError(errorText(err)),
          );
        });
      },
    }),
    [conns, load, toast],
  );

  const requests: PendingShare[] = (sources.list ?? []).flatMap((s) =>
    (bySource[s.id] ?? []).map((item) => ({ sourceId: s.id, sourceName: s.name, item })),
  );
  return { requests, error, reload, actions };
}
