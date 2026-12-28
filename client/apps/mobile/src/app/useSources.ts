import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppState } from "react-native";
import { useOfflineRetry } from "./useOfflineRetry";
import {
  addSource,
  EMPTY_FILTER,
  markRemovedElsewhere,
  SourcesLibraryStore,
  orderSources,
  renameSource,
  sourceId,
  type LibraryFilter,
  type Source,
} from "@cadenza/app-state";
import { createClient, deviceChange, PlainError } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { forget, keptLibraries, type Disk } from "../lib/kept/disk";
import { endReplaced, unreached } from "../lib/owedSignOuts";
import { bearerOf } from "../lib/sourceAuth";
import type { SavedSources, SourceStore, SourceToken } from "../lib/sourceStore";
import { connect, type SourceConn } from "./connections";
import { endOnServer, removals, type SourceHooks } from "./leaveSource";
import { useBadgeShare } from "./useBadgeShare";
import { useNotificationRenewal } from "./useNotificationRenewal";
import { useOwedNotifySettings } from "./useOwedNotifySettings";
import { useSourceModes, type SourceAbout } from "./useSourceModes";

/** The sources, their connections and the merged library, and what changes them. */
export interface Sources extends SourceAbout {
  /** undefined while loading from secure storage. */
  list: Source[] | undefined;
  /** The list as it is now, also before the next render. */
  listNow(): Source[];
  conns: Record<string, SourceConn>;
  /** Whether the person is signed in to it now, also before the next render. */
  isSignedIn(id: string): boolean;
  library: SourcesLibraryStore;
  /** Adds a source signed in with token (or updates the token of one already there). */
  add(url: string, token: SourceToken): Promise<Source>;
  /** Adds a source not signed in yet (one settings sync brought); it shows Sign in. One kept after a removal is ordinary again. */
  addSignedOut(url: string, name?: string): Promise<void>;
  rename(id: string, name: string): Promise<void>;
  remove(id: string): Promise<void>;
  /**
   * Another device removed it: it goes from here too, or stays, marked, while something written for it was not sent.
   * `was` is the source as the sync read it: when the person changed it since, nothing happens.
   */
  removedElsewhere(was: Source): Promise<void>;
  /** comingBack: to sign in again at once, so unsent words stay for the same person. */
  signOut(id: string, comingBack?: boolean): Promise<void>;
  /** Calls f with each change on a source and the event and its kind, or neither when changes may have been missed; returns the unsubscribe. */
  onChange(f: (id: string, kind?: string, e?: ChangeEvent) => void): () => void;
}

/**
 * useSources keeps the sources in secure storage and one connection per source. diskOf gives each source's kept
 * files; it must be the same function on every render.
 */
export function useSources(store: SourceStore, diskOf: (id: string) => Disk, on: SourceHooks = {}): Sources {
  const savedSources = useSavedSources(store);
  const { saved, listNow, tokens, signedOut, change } = savedSources;
  /** The sources a sign-in is on its way to. */
  const [arriving] = useState(() => new Set<string>());
  const libraryRef = useRef<SourcesLibraryStore | null>(null);
  const filterRef = useRef<LibraryFilter>(EMPTY_FILTER);
  const changes = useChangeListeners();
  const conns = useConnections(store, savedSources, { libraryRef, changes, diskOf, recent: on.recent });

  const list = useMemo(() => (saved ? orderSources(saved.sources) : undefined), [saved]);
  const library = useLibraryStore(list, conns, { libraryRef, filterRef, diskOf });
  const about = useSourceModes(list, conns, library);

  useFollowChanges(conns, library, filterRef.current);
  useOfflineRetry(library);
  useNotificationRenewal(conns, store);
  useOwedNotifySettings(conns, store);
  useBadgeShare(conns, library, store);

  const find = (id: string) => listNow.current.find((s) => s.id === id);
  const endSignIn = (id: string) => {
    const was = find(id);
    // A sign-in since then is not the one to end.
    return endOnServer(store, conns[id], () => (arriving.has(id) || find(id) !== was ? undefined : tokens.current[id]));
  };
  const forgetKept = (id: string) => forget(conns[id], diskOf(id));

  return {
    list,
    listNow: () => listNow.current,
    conns,
    isSignedIn: (id) => !!find(id) && !!tokens.current[id],
    ...about,
    library,
    async add(url, token) {
      // By id: the hosted service is the same source on its web and API hosts.
      const existing = find(sourceId(url));
      const added = existing ? { ok: true as const, source: existing } : addSource(listNow.current, url, Date.now());
      if (!added.ok) throw new PlainError(added.error);
      const { source } = added;
      arriving.add(source.id);
      try {
        const account = await accountOf(source.url, token, !!existing);
        // Whoever signs in starts with nothing kept from a sign-in before.
        await diskOf(source.id)
          .clear()
          .catch(() => undefined);
        // What the last person searched for goes too.
        if (await store.signedInAs(source.id, account, !!existing)) void library.setFilter(EMPTY_FILTER);
        const was = tokens.current[source.id];
        tokens.current[source.id] = token;
        await store.setToken(source.id, token);
        // Its notifications would go on coming to this phone. The new sign-in doesn't wait for it.
        if (was && bearerOf(was) !== bearerOf(token))
          void endReplaced(store, source.url, was, { fetch: (input, init) => globalThis.fetch(input, init), now: Date.now }).catch(
            () => undefined,
          );
        // Signing in to one that another device removed takes it back.
        await change((now) => markRemovedElsewhere(now.some((s) => s.id === source.id) ? now : [...now, source], source.id, false));
      } finally {
        arriving.delete(source.id);
      }
      return source;
    },
    async addSignedOut(url, name) {
      const id = sourceId(url);
      if (!find(id) && !arriving.has(id)) await store.forgetLeftovers(id);
      await change((now) => {
        const here = now.find((s) => s.id === id);
        if (here) return here.removedElsewhere ? renameSource(markRemovedElsewhere(now, here.id, false), here.id, name ?? "") : now;
        const added = addSource(now, url, Date.now());
        if (!added.ok) return now;
        return name ? renameSource(added.list, added.source.id, name) : added.list;
      });
    },
    rename: (id, name) => change((now) => renameSource(now, id, name)),
    ...removals({ savedSources, on, endSignIn, forgetKept, arriving }),
    async signOut(id, comingBack = false) {
      await endSignIn(id);
      const gone = signedOut(id, comingBack);
      await forgetKept(id);
      await gone;
    },
    onChange: changes.onChange,
  };
}

/**
 * The account a new sign-in is for, or "" when the server doesn't say. listed: the source was here before, so this may
 * be the same person: a server that can't be reached then fails the sign-in, as what they wrote would go otherwise.
 */
async function accountOf(url: string, token: SourceToken, listed: boolean): Promise<string> {
  const client = createClient({ baseUrl: url, token: () => (token.kind === "app" ? token.access : token.token) });
  return client.call("me").then(
    (me) => me.owner_id,
    (e: unknown) => {
      if (listed && unreached(e)) throw e;
      return "";
    },
  );
}

/** List edits and fresh sign-ins replace just the affected Source. Signing out keeps it but changes signedIn. */
function useConnections(
  store: SourceStore,
  savedSources: ReturnType<typeof useSavedSources>,
  o: {
    libraryRef: { current: SourcesLibraryStore | null };
    changes: ReturnType<typeof useChangeListeners>;
    recent: SourceHooks["recent"];
    diskOf: (id: string) => Disk;
  },
): Record<string, SourceConn> {
  const { saved, tokens, signedOut } = savedSources;
  const { libraryRef, changes, diskOf, recent } = o;
  const connectionFor = useMemo(() => {
    const bySource = new WeakMap<Source, SourceConn>();
    return (s: Source) => {
      const previous = bySource.get(s);
      if (previous && previous.signedIn === !!tokens.current[s.id]) return previous;
      const conn = connect(s, {
        recent,
        token: (id) => tokens.current[id] ?? null,
        saveToken: async (id, t) => {
          tokens.current[id] = t;
          await store.setToken(id, t);
        },
        onSignedOut: (id) => {
          void signedOut(id, true);
          void forget(conn, diskOf(id));
        },
        onOwn: (id, artifactId) => void libraryRef.current?.reload(id, artifactId),
        onChange: (id, kind, e, own) => {
          if (!deviceChange(kind)) void libraryRef.current?.reload(id, own);
          changes.notify(id, kind, e);
        },
        onResync: (id) => {
          void libraryRef.current?.reload(id);
          changes.notify(id);
        },
        disk: diskOf,
      });
      bySource.set(s, conn);
      return conn;
    };
  }, [store, signedOut, tokens, changes, diskOf, libraryRef, recent]);
  return useMemo(() => Object.fromEntries((saved?.sources ?? []).map((s) => [s.id, connectionFor(s)])), [saved, connectionFor]);
}

/** The merged library over the signed-in sources, rebuilt when they change; it keeps the person's filter. */
function useLibraryStore(
  list: Source[] | undefined,
  conns: Record<string, SourceConn>,
  o: { libraryRef: { current: SourcesLibraryStore | null }; filterRef: { current: LibraryFilter }; diskOf: (id: string) => Disk },
): SourcesLibraryStore {
  const { libraryRef, filterRef, diskOf } = o;
  return useMemo(() => {
    filterRef.current = libraryRef.current?.getState().filter ?? filterRef.current;
    const l = new SourcesLibraryStore({
      kept: keptLibraries(
        diskOf,
        (list ?? []).map((s) => s.id),
      ),
      connections: (list ?? []).map((s) => ({
        source: s,
        client: conns[s.id]?.signedIn ? (conns[s.id]?.client ?? null) : null,
      })),
    });
    libraryRef.current = l;
    return l;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the refs are stable; rebuild only for new sources or connections
  }, [list, conns, diskOf]);
}

function useChangeListeners() {
  const [listeners] = useState(() => new Set<(id: string, kind?: string, e?: ChangeEvent) => void>());
  return useMemo(
    () => ({
      notify: (id: string, kind?: string, e?: ChangeEvent) => listeners.forEach((f) => f(id, kind, e)),
      onChange: (f: (id: string, kind?: string, e?: ChangeEvent) => void) => {
        listeners.add(f);
        return () => void listeners.delete(f);
      },
    }),
    [listeners],
  );
}

function useSavedSources(store: SourceStore) {
  const [saved, setSaved] = useState<SavedSources | undefined>(undefined);
  // Tokens change on every refresh; keep them out of React state so a refresh
  // doesn't rebuild every connection.
  const tokens = useRef<Record<string, SourceToken>>({});
  // The list as it is now: several changes in a row, as sync makes them, come before the next render.
  const listNow = useRef<Source[]>([]);

  useEffect(() => {
    void store.load().then(
      (s) => {
        tokens.current = s.tokens;
        listNow.current = s.sources;
        setSaved(s);
      },
      () => setSaved({ sources: [], tokens: {} }),
    );
  }, [store]);

  const changes = useRef<Promise<void>>(Promise.resolve());
  /** Changes the list as it is when its turn comes, one change after another, so none is lost to another. */
  const change = useCallback(
    (next: (now: Source[]) => Source[]): Promise<void> => {
      const done = changes.current.then(async () => {
        const sources = next(listNow.current);
        if (sources === listNow.current) return;
        await store.saveSources(sources);
        listNow.current = sources;
        setSaved({ sources, tokens: { ...tokens.current } });
      });
      changes.current = done.catch(() => undefined);
      return done;
    },
    [store],
  );

  /** Signs out on this phone. Rejects when the phone could not delete what goes with it. */
  const leave = useCallback(
    async (id: string, ended: boolean) => {
      // The person signing out counts, also when the server had ended the sign-in just before.
      if (ended && !tokens.current[id]) return;
      delete tokens.current[id];
      const gone = store.signOut(id, ended);
      setSaved((s) => s && { ...s, tokens: { ...tokens.current } });
      await gone;
    },
    [store],
  );
  // A phone that can't delete the words now does so before someone else signs in here.
  const signedOut = useCallback((id: string, ended: boolean) => leave(id, ended).catch(() => undefined), [leave]);

  return { saved, listNow, tokens, change, leave, signedOut };
}

/** Follows each signed-in source's changes while the app is on screen, and loads the library. */
function useFollowChanges(conns: Record<string, SourceConn>, library: SourcesLibraryStore, filter: LibraryFilter): void {
  const [following] = useState(() => new Set<SourceConn>());
  useEffect(() => {
    return () => {
      following.forEach((c) => c.sync.stop());
      following.clear();
    };
  }, [following]);
  useEffect(() => {
    const follow = (active: boolean) => {
      for (const c of following) {
        if (active && conns[c.source.id] === c) continue;
        c.sync.stop();
        following.delete(c);
      }
      if (!active) return;
      for (const c of Object.values(conns)) {
        if (!c.signedIn || following.has(c)) continue;
        following.add(c);
        void c.sync.start();
        void c.viewer.refresh();
      }
    };
    follow(AppState.currentState !== "background" && AppState.currentState !== "inactive");
    void library.setFilter(filter);
    const sub = AppState.addEventListener("change", (s) => {
      follow(s === "active");
      if (s === "active") void library.reload();
    });
    return () => sub.remove();
    // The filter only seeds a new library; later changes go through the store.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- see above
  }, [conns, library, following]);
}
