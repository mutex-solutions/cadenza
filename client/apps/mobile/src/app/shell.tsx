import { createContext, useContext, useMemo, useSyncExternalStore, type ReactNode } from "react";
import type { RecentState, RecentStore, SourcesLibraryState } from "@cadenza/app-state";
import { AppContext, type AppContextValue } from "../context";
import type { NavAction } from "../lib/nav";
import { devicesOf, type SourceStore } from "../lib/sourceStore";
import type { Appearance, LookPrefs } from "../theme";
import type { NotifyAsk } from "./useNotifyAsk";
import type { SettingsSync } from "./useSettingsSync";
import type { Sources } from "./useSources";

/** What every screen can reach: the sources, navigation, the look and messages. */
export interface Shell {
  sources: Sources;
  store: SourceStore;
  nav: (a: NavAction) => void;
  /** Shared by every link opener on this stack. */
  beginLink?: () => () => boolean;
  appearance: Appearance;
  setAppearance: (a: Appearance) => void;
  /** Style, and Colours under Terminal (Settings, and ⋯ → Theme). */
  look: LookPrefs;
  setLook: (l: Partial<LookPrefs>) => void;
  /** A short message at the bottom; with undo, an Undo button. It stays for ms when that is not the usual time. */
  toast: (text: string, undo?: () => void, ms?: number, watchUndo?: (remove: () => void) => () => void) => void;
  /** Says what happened by itself, with Open when there is something to open, or Undo. It waits while there is an Undo. */
  news: (text: string, open?: () => void, undo?: () => void) => void;
  /** Hides the notice that a source needs a newer app until the app starts again; absent once hidden. */
  dismissUpdate: (() => void) | undefined;
  /** Settings sync for this phone; absent in tests that don't need it. */
  settingsSync?: SettingsSync;
  /** What the library says about notifications on this phone; absent in tests that don't need it. */
  notify?: NotifyAsk;
  /** What this phone opened (Recently viewed); absent in tests that don't need it. */
  recent?: RecentStore;
}

export const ShellContext = createContext<Shell | null>(null);

export function useShell(): Shell {
  const v = useContext(ShellContext);
  if (!v) throw new Error("useShell outside the app");
  return v;
}

/** The merged library, as it changes. */
export function useLibrary(): SourcesLibraryState {
  const { library } = useShell().sources;
  return useSyncExternalStore(library.subscribe, library.getState);
}

const NOTHING_OPENED: RecentState = { entries: [], showing: false };
const noChanges = () => () => undefined;

/** Recently viewed, as it changes. */
export function useRecent(): RecentState {
  const recent = useShell().recent;
  return useSyncExternalStore(recent?.subscribe ?? noChanges, recent?.getState ?? (() => NOTHING_OPENED));
}

/** SourceScope gives the screens inside it one source's client, sync and files. */
export function SourceScope(props: { sourceId: string; children: ReactNode; fallback?: ReactNode }) {
  const { sources, store, nav } = useShell();
  const conn = sources.conns[props.sourceId];
  const value = useMemo<AppContextValue | null>(() => {
    if (!conn) return null;
    const id = conn.source.id;
    return {
      sourceId: id,
      client: conn.client,
      sync: conn.sync,
      serverUrl: conn.source.url,
      files: conn.files,
      viewer: conn.viewer,
      drafts: conn.drafts,
      trustedDeviceId: conn.trustedDeviceId,
      nav,
      devices: devicesOf(store, id),
    };
  }, [conn, store, nav]);
  if (!value) return <>{props.fallback ?? null}</>;
  return <AppContext.Provider value={value}>{props.children}</AppContext.Provider>;
}
