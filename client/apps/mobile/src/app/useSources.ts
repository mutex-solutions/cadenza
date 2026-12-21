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
import type { SavedSources, SourceStore, SourceToken } from "../lib/sourceStore";
import { connect, type SourceConn } from "./connections";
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
  library: SourcesLibraryStore;
  /** Adds a source signed in with token (or updates the token of one already there). */
  add(url: string, token: SourceToken): Promise<Source>;
  /** Adds a source not signed in yet (one settings sync brought); it shows Sign in. */
  addSignedOut(url: string, name?: string): Promise<void>;
  rename(id: string, name: string): Promise<void>;
  remove(id: string): Promise<void>;
  signOut(id: string): Promise<void>;
  /** Calls f with each change on a source and the event's kind; returns the unsubscribe. */
  onChange(f: (id: string, kind: string) => void): () => void;
}

/** useSources keeps the sources in secure storage and one connection per source. */
export function useSources(store: SourceStore): Sources {
  const { saved, setSaved, tokens, signedOut } = useSavedSources(store);
  const libraryRef = useRef<SourcesLibraryStore | null>(null);
  const filterRef = useRef<LibraryFilter>(EMPTY_FILTER);
  const changes = useChangeListeners();

  const conns = useMemo(() => {
    const out: Record<string, SourceConn> = {};
    for (const s of saved?.sources ?? []) {
      out[s.id] = connect(s, {
        token: (id) => tokens.current[id] ?? null,
        saveToken: async (id, t) => {
          tokens.current[id] = t;
          await store.setToken(id, t);
        },
        onSignedOut: signedOut,
        onChange: (id, kind) => {
          void libraryRef.current?.reload(id);
          changes.notify(id, kind);
        },
      });
    }
    return out;
    // saved.tokens changes when a source signs in or out: rebuild then.
  }, [saved, store, signedOut, tokens, changes]);

  const list = useMemo(() => (saved ? orderSources(saved.sources) : undefined), [saved]);
  const about = useSourceModes(list, conns);
  const library = useLibraryStore(list, conns, about.modes, libraryRef, filterRef);

  useFollowChanges(conns, library, filterRef.current);
  useOfflineRetry(library);
  useNotificationRenewal(conns, store);

  const persist = useCallback(
    async (sources: Source[]) => {
      await store.saveSources(sources);
      setSaved({ sources, tokens: { ...tokens.current } });
    },
    [store, setSaved, tokens],
  );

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
      // Sign out on the server too, so the app's sign-in and its push stop there.
      await conns[id]?.client.call("logout").catch(() => undefined);
      await store.signOut(id);
      delete tokens.current[id];
      await persist(removeSource(saved?.sources ?? [], id));
    },
    async signOut(id) {
      await conns[id]?.client.call("logout").catch(() => undefined);
      signedOut(id);
    },
    onChange: changes.onChange,
  };
}

/** The merged library over the signed-in sources, rebuilt when they change; it keeps the person's filter. */
function useLibraryStore(
  list: Source[] | undefined,
  conns: Record<string, SourceConn>,
  modes: Record<string, string>,
  libraryRef: { current: SourcesLibraryStore | null },
  filterRef: { current: LibraryFilter },
): SourcesLibraryStore {
  return useMemo(() => {
    filterRef.current = libraryRef.current?.getState().filter ?? filterRef.current;
    const l = new SourcesLibraryStore({
      connections: (list ?? []).map((s) => ({
        source: s,
        client: conns[s.id]?.signedIn ? (conns[s.id]?.client ?? null) : null,
        ...(modes[s.id] ? { mode: modes[s.id] } : {}),
      })),
    });
    libraryRef.current = l;
    return l;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the refs are stable; rebuild only for new sources, connections or modes
  }, [list, conns, modes]);
}

function useChangeListeners() {
  const [listeners] = useState(() => new Set<(id: string, kind: string) => void>());
  return useMemo(
    () => ({
      notify: (id: string, kind: string) => listeners.forEach((f) => f(id, kind)),
      onChange: (f: (id: string, kind: string) => void) => {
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
    (id: string) => {
      if (!tokens.current[id]) return;
      delete tokens.current[id];
      void store.signOut(id);
      setSaved((s) => s && { ...s, tokens: { ...tokens.current } });
    },
    [store],
  );

  return { saved, setSaved, tokens, signedOut };
}

/**
 * Asks each source's server once what it is: its mode, so a Public server shows as "Public" rather than a guessed
 * "Local", and whether it has Cadenza Hosted turned off.
 */
function useSourceModes(list: Source[] | undefined, conns: Record<string, SourceConn>): Pick<Sources, "modes" | "hostedOffBy"> {
  const [modes, setModes] = useState<Record<string, string>>({});
  const [hostedOff, setHostedOff] = useState<Record<string, boolean>>({});
  useEffect(() => {
    let live = true;
    for (const c of Object.values(conns)) {
      const id = c.source.id;
      if (id === sourceId(HOSTED_URL)) continue;
      void c.client.call("version").then(
        (v) => {
          if (!live) return;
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
  return { modes, hostedOffBy: list?.find((s) => hostedOff[s.id]) };
}

function modeLabel(mode: string): string {
  return mode ? mode.charAt(0).toUpperCase() + mode.slice(1) : "Local";
}

/** Follows each signed-in source's changes while the app is on screen, and loads the library. */
function useFollowChanges(conns: Record<string, SourceConn>, library: SourcesLibraryStore, filter: LibraryFilter): void {
  useEffect(() => {
    const live = Object.values(conns).filter((c) => c.signedIn);
    const start = () => live.forEach((c) => void c.sync.start());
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
