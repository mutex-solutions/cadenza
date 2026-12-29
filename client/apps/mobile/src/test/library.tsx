import { jest } from "@jest/globals";
import type { ReactNode } from "react";
import {
  EMPTY_FILTER,
  type GroupBy,
  type LibraryFilter,
  type RecentStore,
  type Source,
  type SourceLibrary,
  type SourcesLibraryState,
  type StarEnd,
} from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { ShellContext, type Shell } from "../app/shell";
import { SafeArea } from "./safeArea";
import { keptDrafts } from "./shellSources";

export { libItem, yourItem } from "@cadenza/app-state/test/library";

/** One signed-in source's library, with machine m1 ("vm0") online. */
export function sourceLib(id: string, items: LibraryItem[], extra: Partial<SourceLibrary> = {}): SourceLibrary {
  return {
    source: { id, name: id, host: `${id}.example`, mode: "Local" },
    signedIn: true,
    reachable: true,
    items,
    machines: [{ id: "m1", name: "vm0", online: true }],
    ...extra,
  };
}

/** A stand-in for SourcesLibraryStore: holds a state, and records what the screen asks of it. */
export function fakeLibrary(initial: Partial<SourcesLibraryState> = {}) {
  let state: SourcesLibraryState = {
    libs: [],
    loading: false,
    refreshing: false,
    error: null,
    filter: EMPTY_FILTER,
    ...initial,
    allLibs: initial.allLibs ?? initial.libs ?? [],
  };
  const listeners = new Set<() => void>();
  return {
    subscribe: (fn: () => void) => {
      listeners.add(fn);
      return () => void listeners.delete(fn);
    },
    getState: () => state,
    setFilter: jest.fn(async (filter: LibraryFilter) => {
      state = { ...state, filter };
      listeners.forEach((fn) => fn());
    }),
    refresh: jest.fn(async () => undefined),
    loadMore: jest.fn(async (_id: string) => undefined),
    reload: jest.fn(async (_id?: string) => undefined),
    star: jest.fn(async (_id: string, _artifact: string, _on: boolean): Promise<StarEnd> => "taken"),
    setGroupBy: jest.fn((_by: GroupBy) => undefined),
    showNew: jest.fn((): { source: string; id: string } | undefined => undefined),
    showMore: jest.fn(async (_id: string, _box: string) => undefined),
    showFewer: jest.fn((_id: string, _box: string, _keep?: string) => undefined),
    toggleBox: jest.fn((_id: string, _box: string) => undefined),
    reveal: jest.fn((_id: string, _artifact: string) => undefined),
    removed: jest.fn((_id: string, _artifact: string) => undefined),
    returned: jest.fn((_id: string, _artifact: string) => undefined),
    markSeen: jest.fn((_id: string, _artifact: string) => undefined),
    /** Changes the state, as a reload or a live update would. */
    emit: (next: Partial<SourcesLibraryState>) => {
      state = { ...state, ...next };
      listeners.forEach((fn) => fn());
    },
  };
}

/**
 * A render wrapper giving screens a shell with this library, and recording
 * toasts. The configured sources are the library's unless given; conns are
 * the sources' connections, by id; recent is Recently viewed, if the test needs it.
 */
export function shellWith(
  library: ReturnType<typeof fakeLibrary>,
  list?: Source[],
  conns: Record<string, unknown> = {},
  recent?: RecentStore,
  about: { movedTo?: Record<string, string> } = {},
) {
  const toast = jest.fn();
  const sources = list ?? library.getState().libs.map((l) => l.source);
  const listeners = new Set<(id: string, kind?: string) => void>();
  const onChange = (f: (id: string, kind?: string) => void) => {
    listeners.add(f);
    return () => void listeners.delete(f);
  };
  const sync = { getState: () => ({ connection: "polling" }), subscribe: () => () => undefined };
  const all = Object.fromEntries(
    Object.entries(conns).map(([id, c]) => [
      id,
      { drafts: keptDrafts(c as object, id), ...(c as object), sync: { ...sync, ...(c as { sync?: object }).sync } },
    ]),
  );
  const nav = jest.fn();
  const shell = { nav, sources: { library, list: sources, conns: all, onChange, ...about }, toast, recent } as unknown as Shell;
  /** Delivers a change event on a source, as its change feed would; no kind when changes may have been missed. */
  const change = (id: string, kind?: string) => listeners.forEach((f) => f(id, kind));
  /** Signs a source out, or in with another client; the screen sees it with the next emit of the library. */
  const reconnect = (id: string, conn: object) => {
    const conns = { ...shell.sources.conns, [id]: { ...shell.sources.conns[id], ...conn } };
    (shell as { sources: object }).sources = { ...shell.sources, conns };
  };
  function Wrapper(props: { children: ReactNode }) {
    return (
      <SafeArea>
        <ShellContext.Provider value={shell}>{props.children}</ShellContext.Provider>
      </SafeArea>
    );
  }
  return { Wrapper, nav, toast, change, reconnect };
}
