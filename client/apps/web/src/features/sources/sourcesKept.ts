// What this browser keeps about the other servers, and forgetting it. All tabs share it, so it goes at the moment
// somebody signs out: done later, when registry.ts has loaded, it would end the sign-ins made since in another tab.
import { checkServerUrl, parseSources, sourceId, type Source } from "@cadenza/app-state";
import { dropToken, keptTokens, TOKEN_PREFIX, type TokenShelf } from "@cadenza/app-state/web";
import { forgetWords } from "../../app/unsentWords.ts";
import type { RegistryDeps } from "./sourceModel.ts";

export const LIST_KEY = "cadenza.sources";
export const HOME_NAME_KEY = "cadenza.source-home";
/** Sign-outs the other servers have not heard of (owedSignOuts.ts). */
export const OWED_KEY = "cadenza.source-signouts";
export const PENDING_KEY = "cadenza.source-pending";
/** The home account the list and tokens belong to: another account signing in here starts empty. */
const ACCOUNT_KEY = "cadenza.source-account";

export const LOOPBACK = ["localhost", "127.0.0.1", "[::1]"];

type Kept = Pick<RegistryDeps, "shelf" | "tab" | "origin" | "homeApi">;

export function read(shelf: TokenShelf, key: string): string | null {
  try {
    return shelf.getItem(key);
  } catch {
    return null; // storage blocked: nothing is kept
  }
}

export function keep(shelf: TokenShelf, key: string, value: string | null): void {
  try {
    if (value === null) shelf.removeItem(key);
    else shelf.setItem(key, value);
  } catch {
    /* storage blocked: it lasts until the page reloads */
  }
}

/** A sign-out its server has not heard of. */
export interface Owed {
  url: string;
  refresh: string;
  since: number;
}

export function readOwed(shelf: TokenShelf): Owed[] {
  try {
    const list = JSON.parse(read(shelf, OWED_KEY) ?? "[]") as Owed[];
    return list.filter((o) => typeof o.url === "string" && typeof o.refresh === "string" && typeof o.since === "number");
  } catch {
    return [];
  }
}

export const keepOwed = (shelf: TokenShelf, list: Owed[]) => keep(shelf, OWED_KEY, list.length ? JSON.stringify(list) : null);

export const homeIds = (d: Kept) => ["home", sourceId(d.origin), sourceId(d.homeApi || d.origin)];

/**
 * A source address this web app talks to: a server root over https (http only on this computer), never this
 * server itself, with no query, fragment or user.
 */
export function allowedUrl(url: string, home: readonly string[]): boolean {
  const checked = checkServerUrl(url);
  const u = new URL(checked.ok ? url : "x:");
  return (
    checked.ok &&
    checked.url === url &&
    !home.includes(sourceId(url)) &&
    u.pathname === "/" &&
    (u.protocol === "https:" || LOOPBACK.includes(u.hostname))
  );
}

export function readList(d: Kept): Source[] {
  const home = homeIds(d);
  return parseSources(read(d.shelf, LIST_KEY)).filter((s) => s.id === sourceId(s.url) && allowedUrl(s.url, home));
}

export const dropPending = (d: Kept) => keep(d.tab ?? d.shelf, PENDING_KEY, null);

/** Makes account the one the list belongs to. True when it was another's, whose things have to go. */
export function takeList(d: Kept, account: string): boolean {
  const owner = read(d.shelf, ACCOUNT_KEY);
  if (owner !== account) keep(d.shelf, ACCOUNT_KEY, account);
  return !!owner && owner !== account;
}

function dropTokens(d: Kept): void {
  for (const id of keptTokens(d.shelf)) dropToken(d.shelf, id);
  dropPending(d);
}

/** The home account signed out: every sign-in ends here, and is noted for its server to hear of. */
export function endKept(d: Kept, now: number): void {
  const left = readList(d).flatMap(({ id, url }) => {
    const refresh = read(d.shelf, TOKEN_PREFIX + id);
    return refresh ? [{ url, refresh, since: now }] : [];
  });
  if (left.length) keepOwed(d.shelf, [...readOwed(d.shelf), ...left]);
  dropTokens(d);
}

/** This server lets its web app reach no other: nothing of them stays but the list. */
export function closeKept(d: Kept): void {
  for (const { id } of readList(d)) forgetWords(id);
  keepOwed(d.shelf, []);
  dropTokens(d);
}

/** Drops the list, the names and the sign-ins. */
export function forgetKept(d: Kept): void {
  keep(d.shelf, LIST_KEY, null);
  keep(d.shelf, HOME_NAME_KEY, null);
  dropTokens(d);
}
