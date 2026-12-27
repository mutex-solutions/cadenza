// The registry's model: what a source looks like to the screens, what it needs from the browser, and pure helpers.
import { stillReading, type LibraryFilters, type RecentStore, type Source } from "@cadenza/app-state";
import { type LibraryState, type LibraryStore, type TokenShelf } from "@cadenza/app-state/web";
import type { Client, SyncEngine, SyncState } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";

export const LOOPBACK = ["localhost", "127.0.0.1", "[::1]"];

/** How a source is doing, for its band and its row in the sidebar. */
export type SourceStatus = "signed-out" | "loading" | "ok" | "offline";

export interface SourceView {
  source: Source;
  status: SourceStatus;
  /** What needs you there. */
  needs: number;
  total: number;
  matching: number;
  /** A search there may miss text: it still reads older artifacts. */
  reading?: boolean;
  starred: number;
  /** New rows behind the New button. */
  waiting: number;
  /** When the source last answered (ms), while it can't be reached. */
  lastOk?: number;
  /** The server's mode, from its /api/v1/version: "local", "public". */
  mode?: string;
}

/** What the source list, bands and settings show. */
export interface SourcesState {
  /** The home server lets its web app add other servers (/api/v1/version web_sources). */
  enabled: boolean;
  sources: SourceView[];
  /** This server's mode, for its band. */
  homeMode: string;
  homeName: string;
  /** The home server turned Cadenza Hosted off (CADENZA_HOSTED=off). */
  hostedOff: boolean;
  /** The one source shown, "home" for this server, or null for all. */
  only: string | null;
  adding: boolean;
  /** The address Add a source opens with. */
  addingUrl: string;
  session: string;
}

export interface SourceScope {
  source: Source;
  client: Client;
  library: LibraryStore;
  sync: SyncEngine;
}

/** What the registry needs from the browser; tests pass fakes. */
export interface RegistryDeps {
  recent?: RecentStore;
  shelf: TokenShelf;
  fetch: typeof fetch;
  /** A verifier belongs to the tab that started sign-in, unlike refresh tokens. */
  tab?: TokenShelf;
  onSignInError?: (message: string) => void;
  homeApi?: string;
  exclusive?: (id: string, run: () => Promise<void>) => Promise<void>;
  assign: (url: string) => void;
  origin: string;
  now?: () => number;
  pollMs?: number;
  crypto?: { random(n: number): Uint8Array; sha256(d: Uint8Array): Promise<Uint8Array> };
  /** Called for every change on a source, with its client and the source's id. */
  onEvent?: (client: Client, e: ChangeEvent, id: string) => void;
  /** Called when something needs you on a source, with the source's name. */
  onNeedsYou?: (name: string, needs: number) => void;
}

/**
 * Why a page at this address can't sign in to another source, or "" when it can. A source hands a sign-in only to a
 * web app opened by https or on its own computer, and elsewhere the browser has no SubtleCrypto for the challenge.
 */
export function signInBlock(origin: string): string {
  let u: URL;
  try {
    u = new URL(origin);
  } catch {
    return "";
  }
  if (u.protocol !== "http:" || LOOPBACK.includes(u.hostname)) return "";
  return "A page opened by plain http:// can't sign in to another source. Open Cadenza by its https:// address, or at http://localhost on the computer it runs on.";
}

export const webCrypto = {
  random: (n: number) => globalThis.crypto.getRandomValues(new Uint8Array(n)),
  sha256: async (d: Uint8Array) => new Uint8Array(await globalThis.crypto.subtle.digest("SHA-256", Uint8Array.from(d))),
};

/** A sign-in on its way, bound to the source's address and the home account that started it (finish.ts redeems it). */
export interface Pending {
  id: string;
  url: string;
  verifier: string;
  state: string;
  account: string;
  at: number;
}

/**
 * The filters another source gets: the same search and chips, never a machine or session of this server.
 * @internal Exported for its tests.
 */
export function sourceFilters(f: LibraryFilters): LibraryFilters {
  return { ...f, machine: "", session: "" };
}

/** Whether the last request that followed a server's changes, or opened something there, didn't reach it. */
export const isAway = (s: Pick<SyncState, "connection">): boolean => s.connection === "offline";

export function statusOf(signedIn: boolean, s: Pick<LibraryState, "ready" | "error">): SourceStatus {
  if (!signedIn || s.error?.unauthorized) return "signed-out";
  if (s.error) return "offline";
  return s.ready ? "ok" : "loading";
}

/** What the screens show of one source, from its library as it stands; without one it's loading or signed out. */
export function viewOf(
  source: Source,
  now: { signedIn: boolean; library?: LibraryState; away?: boolean; lastOk?: number; mode?: string },
): SourceView {
  const { signedIn, library, away, lastOk, mode } = now;
  const answered = library ? statusOf(signedIn, library) : signedIn ? "loading" : "signed-out";
  const status = away && answered === "ok" ? "offline" : answered;
  return {
    source,
    status,
    needs: library?.counts?.needs_you ?? 0,
    total: library?.counts?.total ?? 0,
    // A count is of the search it answered.
    matching: (library?.searched === library?.filters.q && library?.counts?.matching) || 0,
    starred: library?.counts?.starred ?? 0,
    waiting: library?.view.waiting.length ?? 0,
    ...(library && stillReading(library.filters.q, [library.view]) ? { reading: true } : {}),
    ...(mode ? { mode } : {}),
    ...(status === "offline" && lastOk ? { lastOk } : {}),
  };
}
