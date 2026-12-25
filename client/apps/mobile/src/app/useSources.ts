import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AppState } from "react-native";
import { useOfflineRetry } from "./useOfflineRetry";
import {
  addSource,
  EMPTY_FILTER,
  HOSTED_URL,
  SourcesLibraryStore,
  orderSources,
  removeSource,
  renameSource,
  sourceId,
  type LibraryFilter,
  type Source,
} from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { forget, keptLibraries, type Disk } from "../lib/kept/disk";
import { oweSignOut, unreached } from "../lib/owedSignOuts";
import type { SavedSources, SourceStore, SourceToken } from "../lib/sourceStore";
import { versionOlder } from "../lib/versionOlder";
import { runningVersion } from "../native/appVersion";
import { connect, type SourceConn } from "./connections";
import { useBadgeShare } from "./useBadgeShare";
import { useNotificationRenewal } from "./useNotificationRenewal";

/** The sources, their connections and the merged library, and what changes them. */
export interface Sources {
  /** undefined while loading from secure storage. */
  list: Source[] | undefined;
  conns: Record<string, SourceConn>;
  /** Each source's mode as the band and Settings name it ("Local", "Public", "Hosted"), once known. */
  modes: Record<string, string>;
  /** The first source whose server has Cadenza Hosted turned off, so the app doesn't offer it; undefined when none does. */
  hostedOffBy: Source | undefined;
  /** The first source whose server needs a newer app than this one; undefined when none does. */
  updateFor: Source | undefined;
  library: SourcesLibraryStore;
  /** Adds a source signed in with token (or updates the token of one already there). */
  add(url: string, token: SourceToken): Promise<Source>;
  /** Adds a source not signed in yet (one settings sync brought); it shows Sign in. */
  addSignedOut(url: string, name?: string): Promise<void>;
  rename(id: string, name: string): Promise<void>;
  remove(id: string): Promise<void>;
  /** comingBack: to sign in again at once, so unsent words stay for the same person. */
  signOut(id: string, comingBack?: boolean): Promise<void>;
  /** Calls f with each change on a source and the event and its kind, or neither when changes may have been missed; returns the unsubscribe. */
  onChange(f: (id: string, kind?: string, e?: ChangeEvent) => void): () => void;
}

type Heard = (id: string) => void;

/**
 * useSources keeps the sources in secure storage and one connection per source. diskOf gives each source's kept
 * files; it must be the same function on every render. on.removed hears of each source removed from this phone;
 * on.left of each one the person signed out of or removed, or that someone else signed in to: not of a sign-in that ran out.
 */
export function useSources(store: SourceStore, diskOf: (id: string) => Disk, on: { removed?: Heard; left?: Heard } = {}): Sources {
  const savedSources = useSavedSources(store);
  const { saved, setSaved, tokens, signedOut } = savedSources;
  const libraryRef = useRef<SourcesLibraryStore | null>(null);
  const filterRef = useRef<LibraryFilter>(EMPTY_FILTER);
  const changes = useChangeListeners();
  const conns = useConnections(store, savedSources, { libraryRef, changes, diskOf });

  const list = useMemo(() => (saved ? orderSources(saved.sources) : undefined), [saved]);
  const about = useSourceModes(list, conns);
  const library = useLibraryStore(list, conns, about.modes, { libraryRef, filterRef, diskOf });

  useFollowChanges(conns, library, filterRef.current);
  useOfflineRetry(library);
  useNotificationRenewal(conns, store);
  useBadgeShare(conns, library, store);

  const persist = useCallback(
    async (sources: Source[]) => {
      await store.saveSources(sources);
      setSaved({ sources, tokens: { ...tokens.current } });
    },
    [store, setSaved, tokens],
  );

  const endSignIn = (id: string) => endOnServer(store, conns[id], () => tokens.current[id]);

  return {
    list,
    conns,
    ...about,
    library,
    async add(url, token) {
      const current = saved?.sources ?? [];
      // By id: the hosted service is the same source on its web and API hosts.
      const existing = current.find((s) => s.id === sourceId(url));
      const added = existing ? { ok: true as const, list: current, source: existing } : addSource(current, url, Date.now());
      if (!added.ok) throw new Error(added.error);
      // Whoever signs in starts with nothing kept from a sign-in before.
      await diskOf(added.source.id)
        .clear()
        .catch(() => undefined);
      const someoneElse = await store.signedInAs(added.source.id, await accountOf(added.source.url, token), !!existing);
      // What the last person searched for goes too.
      if (someoneElse) void library.setFilter(EMPTY_FILTER);
      if (someoneElse) on.left?.(added.source.id);
      tokens.current[added.source.id] = token;
      await store.setToken(added.source.id, token);
      await persist(added.list);
      return added.source;
    },
    async addSignedOut(url, name) {
      const current = saved?.sources ?? [];
      if (current.some((s) => s.id === sourceId(url))) return;
      const added = addSource(current, url, Date.now());
      if (!added.ok) return;
      await persist(name ? renameSource(added.list, added.source.id, name) : added.list);
    },
    rename: (id, name) => persist(renameSource(saved?.sources ?? [], id, name)),
    async remove(id) {
      await endSignIn(id);
      await store.signOut(id);
      delete tokens.current[id];
      await forget(conns[id], diskOf(id));
      await persist(removeSource(saved?.sources ?? [], id));
      for (const f of [on.left, on.removed]) f?.(id);
    },
    async signOut(id, comingBack = false) {
      await endSignIn(id);
      const gone = signedOut(id, comingBack);
      await forget(conns[id], diskOf(id));
      await gone;
      on.left?.(id);
    },
    onChange: changes.onChange,
  };
}

/** Signs out on the server too, so the app's sign-in and its push stop there. Out of reach, the sign-out is owed. */
async function endOnServer(store: SourceStore, conn: SourceConn | undefined, tokenNow: () => SourceToken | undefined): Promise<void> {
  try {
    await conn?.client.call("logout");
  } catch (e) {
    const token = tokenNow();
    if (token && conn && unreached(e)) await oweSignOut(store, conn.source.url, token, Date.now()).catch(() => undefined);
  }
}

/** The account a new sign-in is for, or "" when the server doesn't say. */
async function accountOf(url: string, token: SourceToken): Promise<string> {
  const client = createClient({ baseUrl: url, token: () => (token.kind === "app" ? token.access : token.token) });
  return client.call("me").then(
    (me) => me.owner_id,
    () => "",
  );
}

/** One connection per saved source, rebuilt when a source is added or removed, signs in or signs out. */
function useConnections(
  store: SourceStore,
  savedSources: ReturnType<typeof useSavedSources>,
  o: {
    libraryRef: { current: SourcesLibraryStore | null };
    changes: ReturnType<typeof useChangeListeners>;
    diskOf: (id: string) => Disk;
  },
): Record<string, SourceConn> {
  const { saved, tokens, signedOut } = savedSources;
  const { libraryRef, changes, diskOf } = o;
  return useMemo(() => {
    const out: Record<string, SourceConn> = {};
    for (const s of saved?.sources ?? []) {
      out[s.id] = connect(s, {
        token: (id) => tokens.current[id] ?? null,
        saveToken: async (id, t) => {
          tokens.current[id] = t;
          await store.setToken(id, t);
        },
        onSignedOut: (id) => {
          void signedOut(id, true);
          void forget(out[id], diskOf(id));
        },
        onChange: (id, kind, e) => {
          void libraryRef.current?.reload(id);
          changes.notify(id, kind, e);
        },
        onResync: (id) => {
          void libraryRef.current?.reload(id);
          changes.notify(id);
        },
        disk: diskOf,
      });
    }
    return out;
    // saved.tokens changes when a source signs in or out: rebuild then.
  }, [saved, store, signedOut, tokens, changes, diskOf, libraryRef]);
}

/** The merged library over the signed-in sources, rebuilt when they change; it keeps the person's filter. */
function useLibraryStore(
  list: Source[] | undefined,
  conns: Record<string, SourceConn>,
  modes: Record<string, string>,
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
        ...(modes[s.id] ? { mode: modes[s.id] } : {}),
      })),
    });
    libraryRef.current = l;
    return l;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the refs are stable; rebuild only for new sources, connections or modes
  }, [list, conns, modes, diskOf]);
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

  useEffect(() => {
    void store.load().then(
      (s) => {
        tokens.current = s.tokens;
        setSaved(s);
      },
      () => setSaved({ sources: [], tokens: {} }),
    );
  }, [store]);

  const signedOut = useCallback(
    async (id: string, ended: boolean) => {
      // The person signing out counts, also when the server had ended the sign-in just before.
      if (ended && !tokens.current[id]) return;
      delete tokens.current[id];
      const gone = store.signOut(id, ended);
      setSaved((s) => s && { ...s, tokens: { ...tokens.current } });
      // A phone that can't delete them now does so before someone else signs in here.
      await gone.catch(() => undefined);
    },
    [store],
  );

  return { saved, setSaved, tokens, signedOut };
}

/**
 * Asks each source's server once what it is: its mode, so a Public server shows as "Public" rather than a guessed
 * "Local", whether it has Cadenza Hosted turned off, and the oldest app it serves.
 */
function useSourceModes(
  list: Source[] | undefined,
  conns: Record<string, SourceConn>,
): Pick<Sources, "modes" | "hostedOffBy" | "updateFor"> {
  const [modes, setModes] = useState<Record<string, string>>({});
  const [hostedOff, setHostedOff] = useState<Record<string, boolean>>({});
  const [minApp, setMinApp] = useState<Record<string, string>>({});
  useEffect(() => {
    let live = true;
    for (const c of Object.values(conns)) {
      const id = c.source.id;
      void c.client.call("version").then(
        (v) => {
          if (!live) return;
          setMinApp((m) => (m[id] === v.min_app_version ? m : { ...m, [id]: v.min_app_version }));
          // The hosted service is known by name; it has no mode to show.
          if (id === sourceId(HOSTED_URL)) return;
          setModes((m) => (m[id] === modeLabel(v.mode) ? m : { ...m, [id]: modeLabel(v.mode) }));
          setHostedOff((m) => (!!m[id] === (v.hosted_off === true) ? m : { ...m, [id]: v.hosted_off === true }));
        },
        () => undefined,
      );
    }
    return () => {
      live = false;
    };
  }, [conns]);
  return {
    modes,
    hostedOffBy: list?.find((s) => hostedOff[s.id]),
    updateFor: list?.find((s) => versionOlder(runningVersion(), minApp[s.id])),
  };
}

function modeLabel(mode: string): string {
  return mode ? mode.charAt(0).toUpperCase() + mode.slice(1) : "Local";
}

/** Follows each signed-in source's changes while the app is on screen, and loads the library. */
function useFollowChanges(conns: Record<string, SourceConn>, library: SourcesLibraryStore, filter: LibraryFilter): void {
  useEffect(() => {
    const live = Object.values(conns).filter((c) => c.signedIn);
    const start = () =>
      live.forEach((c) => {
        void c.sync.start();
        void c.viewer.refresh();
      });
    const stop = () => live.forEach((c) => c.sync.stop());
    start();
    void library.setFilter(filter);
    const sub = AppState.addEventListener("change", (s) => {
      if (s === "active") {
        start();
        void library.reload();
      } else stop();
    });
    return () => {
      sub.remove();
      stop();
    };
    // The filter only seeds a new library; later changes go through the store.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- see above
  }, [conns, library]);
}
