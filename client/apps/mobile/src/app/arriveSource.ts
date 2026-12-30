// How a source comes to this phone: signed in to, brought by settings sync, or given another name.
import { addSource, markRemovedElsewhere, moveSource, renameSource, sourceForUrl, sourceId, type Source } from "@cadenza/app-state";
import { createClient, PlainError } from "@cadenza/app-transport";
import { homeFetch } from "../lib/homeFetch";
import type { Disk } from "../lib/kept/disk";
import { endReplaced, unreached } from "../lib/owedSignOuts";
import { bearerOf } from "../lib/sourceAuth";
import type { SourceStore, SourceToken } from "../lib/sourceStore";

/** Whether the address a source has now is the one that sent the phone on: never one without https for a source that has it. */
const sentOn = (from: Source, asked: string): boolean =>
  sourceId(from.url) === sourceId(asked) && (asked.startsWith("https:") || !from.url.startsWith("https:"));

interface ArrivalOptions {
  store: SourceStore;
  savedSources: {
    listNow: { readonly current: Source[] };
    tokens: { readonly current: Record<string, SourceToken> };
    change: (next: (now: Source[]) => Source[]) => Promise<void>;
  };
  diskOf: (id: string) => Disk;
  /** The sources a sign-in is on its way to. */
  arriving: Set<string>;
  waits: ((id: string) => Promise<boolean>) | undefined;
  /** Somebody else signs in than before. */
  newPerson: (id: string) => void;
}

async function anotherServer(o: ArrivalOptions, source: Source, server?: string) {
  if (!server) return false;
  const previous = await o.store.serverOf(source.id);
  if (!previous || previous === server) return false;
  if (!o.waits || (await o.waits(source.id)))
    throw new PlainError(
      `Another server is at this address now. Your unsent notes for the old one are still here. Remove ${source.name} to delete them, then sign in again.`,
    );
  return true;
}

export function arrivals(o: ArrivalOptions) {
  const { store, diskOf, arriving, newPerson } = o;
  const { listNow, tokens, change } = o.savedSources;

  return {
    async add(url: string, token: SourceToken, asked?: string): Promise<Source> {
      const list = listNow.current;
      const here = list.find((s) => sourceId(s.url) === sourceId(url));
      // A source that may have moved here. It has only when the same account is there: another server's is a source of its own.
      const from = here ? undefined : (asked && sourceForUrl(list, asked)) || sourceForUrl(list, url);
      const account = from && (await accountOf(url, token, true));
      // Only the server itself can say so: at the address it has now, it sent the phone here. An account's id is no proof:
      // whoever shares with the account knows it, and whoever set a server up has the same one on every server.
      const says = !!asked && !!from && sentOn(from, asked);
      const same = from && says && account?.owner && (await store.isAccount(from.id, account.owner));
      const moved = same && !(await anotherServer(o, from, account.server)) ? moveSource(from, url) : undefined;
      const existing = here ?? moved;
      const added = existing ? { ok: true as const, source: existing } : addSource(listNow.current, url, Date.now());
      if (!added.ok) throw new PlainError(added.error);
      // A server that has moved to https is asked there from now on: its key doesn't go out unencrypted first.
      const https = added.source.url.startsWith("http:") && url.startsWith("https:");
      const source = https ? { ...added.source, url } : added.source;
      arriving.add(source.id);
      try {
        const { owner, server } = moved && account ? account : await accountOf(source.url, token, !!existing);
        const replaced = !!here && !!server && (await store.isAccount(here.id, owner)) && (await anotherServer(o, here, server));
        // Whoever signs in starts with nothing kept from a sign-in before, but for the same account's at another address.
        if (!moved)
          await diskOf(source.id)
            .clear()
            .catch(() => undefined);
        // What the last person searched for goes too.
        if (await store.signedInAs(source.id, owner, !!existing, replaced)) newPerson(source.id);
        if (server) await store.rememberServer(source.id, server);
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
            now.some((s) => s.id === source.id) ? now.map((s) => (s.id === source.id ? moveSource(s, source.url) : s)) : [...now, source],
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
      // One that moved there is here already, under the address it was added at.
      if ((sourceForUrl(listNow.current, url)?.id ?? id) !== id) return;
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
async function accountOf(url: string, token: SourceToken, listed: boolean) {
  const client = createClient({ baseUrl: url, token: () => bearerOf(token), fetch: homeFetch() });
  return client.call("me").then(
    (me) => ({ owner: me.owner_id, server: me.server_id }),
    (e: unknown) => {
      if (listed && unreached(e)) throw e;
      return { owner: "", server: undefined };
    },
  );
}
