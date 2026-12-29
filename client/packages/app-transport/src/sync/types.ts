/** The sync engine's public shapes: its options, the state it publishes, and the EventSource it needs. */
import type { Event as ChangeEvent, ThreadSummary, ThreadView } from "../api.gen.ts";
import type { ApiError, Client } from "../client.ts";
import type { KV } from "../storage.ts";
import type { AskedReads } from "./unansweredReads.ts";

/** The part of EventSource the engine uses; injectable for tests and other platforms. */
export interface EventSourceLike {
  addEventListener(type: string, listener: (e: MessageEvent<string>) => void): void;
  close(): void;
  onerror: ((e: never) => unknown) | null;
  readonly readyState: number;
}
export type EventSourceFactory = (url: string) => EventSourceLike;

/** live: server-sent events; polling: asking every few seconds; offline: can't reach the server. */
type Connection = "connecting" | "live" | "polling" | "offline";

export interface SyncState {
  /** True once the inbox is known, from the saved copy or the server. */
  ready: boolean;
  /** True while what's shown came from the saved copy and the server hasn't answered yet. */
  fromCache: boolean;
  /** Owned artifacts. An older server or a recent open can also supply the summary. */
  inbox: (Pick<ThreadSummary, "id"> & Partial<ThreadSummary>)[];
  /** Threads opened recently, by id. */
  threads: Record<string, ThreadView>;
  /** Threads the server confirmed are gone (404), by id, with the error. */
  unavailable: Record<string, ApiError>;
  /** The number of the last change seen. */
  cursor: number;
  connection: Connection;
  /** The last error, e.g. not logged in. Cleared on the next success. */
  error?: ApiError;
}

export interface SyncOptions {
  client: Client;
  /** What the screens asked for before the server was heard: those reads are asked again when they got no answer. */
  reads?: AskedReads;
  storage: KV;
  /** The web library replaces the inbox; still check for restored threads after a 404. */
  libraryOnly?: boolean;
  /** Makes an EventSource; null or missing uses polling only (e.g. React Native). */
  eventSource?: EventSourceFactory | null;
  /** How often to poll events when there's no live stream. Default 5 s. */
  pollMs?: number;
  /** Changes arriving together are fetched once after this delay. Default 150 ms. */
  debounceMs?: number;
  /** How many threads to keep in the offline copy. Default 30. */
  maxCachedThreads?: number;
  /** Called for every change, e.g. so the machines page can refresh. */
  onEvent?: (e: ChangeEvent) => void;
  /**
   * Called when the engine caught up by reloading instead of reading each change, e.g. after the server
   * restarted: changes were missed without an onEvent, so whatever follows onEvent should reload too.
   */
  onResync?: () => void;
  /** Called by clear(): drops what else is kept of the same person. */
  onClear?: () => Promise<void>;
  /** A current read confirmed the artifact is gone, even if its view is no longer cached. */
  onGone?: (id: string, previous: ThreadView | undefined) => void;
}
