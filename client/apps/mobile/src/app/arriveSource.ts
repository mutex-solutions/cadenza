// How a source comes to this phone: signed in to, brought by settings sync, or given another name.
import { addSource, markRemovedElsewhere, renameSource, sourceId, type Source } from "@cadenza/app-state";
import { createClient, PlainError } from "@cadenza/app-transport";
import { homeFetch } from "../lib/homeFetch";
import type { Disk } from "../lib/kept/disk";
import { endReplaced, unreached } from "../lib/owedSignOuts";
import { bearerOf } from "../lib/sourceAuth";
import type { SourceStore, SourceToken } from "../lib/sourceStore";

export function arrivals(o: {
  store: SourceStore;
  savedSources: {
    listNow: { readonly current: Source[] };
    tokens: { readonly current: Record<string, SourceToken> };
    change: (next: (now: Source[]) => Source[]) => Promise<void>;
  };
  diskOf: (id: string) => Disk;
  /** The sources a sign-in is on its way to. */
  arriving: Set<string>;
  /** Somebody else signs in than before. */
  newPerson: (id: string) => void;
}) {
  const { store, diskOf, arriving, newPerson } = o;
  const { listNow, tokens, change } = o.savedSources;
  return {
    async add(url: string, token: SourceToken): Promise<Source> {
      // By id: the hosted service is the same source on its web and API hosts.
      const existing = listNow.current.find((s) => s.id === sourceId(url));
      const added = existing ? { ok: true as const, source: existing } : addSource(listNow.current, url, Date.now());
      if (!added.ok) throw new PlainError(added.error);
      // A server that has moved to https is asked there from now on: its key doesn't go out unencrypted first.
      const https = added.source.url.startsWith("http:") && url.startsWith("https:");
      const source = https ? { ...added.source, url } : added.source;
      arriving.add(source.id);
      try {
        const account = await accountOf(source.url, token, !!existing);
        // Whoever signs in starts with nothing kept from a sign-in before.
        await diskOf(source.id)
          .clear()
          .catch(() => undefined);
        // What the last person searched for goes too.
        if (await store.signedInAs(source.id, account, !!existing)) newPerson(source.id);
        const was = tokens.current[source.id];
        tokens.current[source.id] = token;
        await store.setToken(source.id, token);
        // Its notifications would go on coming to this phone. The new sign-in doesn't wait for it.
        if (was && bearerOf(was) !== bearerOf(token))
          void endReplaced(store, source.url, was, { fetch: (input, init) => globalThis.fetch(input, init), now: Date.now }).catch(
            () => undefined,
          );
        // Signing in to one that another device removed takes it back.
        await change((now) =>
          markRemovedElsewhere(
            now.some((s) => s.id === source.id) ? now.map((s) => (s.id === source.id ? { ...s, url: source.url } : s)) : [...now, source],
            source.id,
            false,
          ),
        );
      } finally {
        arriving.delete(source.id);
      }
      return source;
    },
    async addSignedOut(url: string, name?: string): Promise<void> {
      const id = sourceId(url);
      if (!listNow.current.some((s) => s.id === id) && !arriving.has(id)) await store.forgetLeftovers(id);
      await change((now) => {
        const here = now.find((s) => s.id === id);
        if (here) return here.removedElsewhere ? renameSource(markRemovedElsewhere(now, here.id, false), here.id, name ?? "") : now;
        const added = addSource(now, url, Date.now());
        if (!added.ok) return now;
        return name ? renameSource(added.list, added.source.id, name) : added.list;
      });
    },
    rename: (id: string, name: string): Promise<void> => change((now) => renameSource(now, id, name)),
  };
}

/**
 * The account a new sign-in is for, or "" when the server doesn't say. listed: the source was here before, so this may
 * be the same person: a server that can't be reached then fails the sign-in, as what they wrote would go otherwise.
 */
async function accountOf(url: string, token: SourceToken, listed: boolean): Promise<string> {
  const client = createClient({ baseUrl: url, token: () => bearerOf(token), fetch: homeFetch() });
  return client.call("me").then(
    (me) => me.owner_id,
    (e: unknown) => {
      if (listed && unreached(e)) throw e;
      return "";
    },
  );
}
