import { createContext, useContext, useSyncExternalStore } from "react";
import type { Client, SyncEngine, SyncState } from "@cadenza/app-transport";
import type { FileUrlCache } from "./lib/fileUrls";
import type { NavAction } from "./lib/nav";

/** The push device this phone registered with one source, if any. */
export interface DeviceIds {
  get(): Promise<string | null>;
  set(id: string): Promise<void>;
  clear(): Promise<void>;
}

/** One source, as the screens inside it (artifact, notifications) see it. */
export interface AppContextValue {
  sourceId: string;
  client: Client;
  sync: SyncEngine;
  serverUrl: string;
  files: FileUrlCache;
  devices: DeviceIds;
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

/** A readable message for any error. */
export function errorText(err: unknown): string {
  if (err && typeof err === "object" && "message" in err) {
    const e = err as { message: string; fix?: string };
    return e.fix ? `${e.message}. ${e.fix}` : e.message;
  }
  return String(err);
}
