import { createContext, useContext, useSyncExternalStore } from "react";
import { errorLine, type Client, type SyncEngine, type SyncState } from "@cadenza/app-transport";
import type { KeptDrafts } from "./lib/kept/drafts";
import type { KeptFiles } from "./lib/kept/files";
import type { KeptViewer } from "./lib/kept/viewer";
import type { NavAction } from "./lib/nav";
import type { DeviceRegistrations } from "./lib/pushRegistration";

/** One source, as the screens inside it (artifact, notifications) see it. */
export interface AppContextValue {
  sourceId: string;
  client: Client;
  sync: SyncEngine;
  serverUrl: string;
  files: Pick<KeptFiles, "get" | "keep" | "copy" | "text" | "notKept" | "picture">;
  viewer: Pick<KeptViewer, "get" | "part">;
  drafts: Pick<KeptDrafts, "gone">;
  devices: DeviceRegistrations;
  /** The server's id for this phone in Local mode, when it is known. */
  trustedDeviceId?: string;
  nav: (a: NavAction) => void;
}

export const AppContext = createContext<AppContextValue | null>(null);

export function useApp(): AppContextValue {
  const v = useContext(AppContext);
  if (!v) throw new Error("useApp outside a source");
  return v;
}

export function useSync(): SyncState {
  const { sync } = useApp();
  return useSyncExternalStore(sync.subscribe, sync.getState);
}

/** A readable message for any error: its message and fix as sentences, worded as the web app words them. */
export const errorText = errorLine;
