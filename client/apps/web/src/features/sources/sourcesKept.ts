// What this browser keeps about the other servers, and forgetting it. All tabs share it, so it goes at the moment
// somebody signs out: done later, when registry.ts has loaded, it would end the sign-ins made since in another tab.
// It is in the first load, so it takes nothing from the modules that show the servers.
import { sourceId } from "@cadenza/app-state";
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

export type Kept = Pick<RegistryDeps, "shelf" | "tab" | "origin" | "homeApi">;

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

/** The rows of a kept list whose fields are what they should be. */
function rows<T extends object>(shelf: TokenShelf, key: string, like: T): T[] {
  try {
    const list = JSON.parse(read(shelf, key) ?? "[]") as T[];
    return list.filter((r) => Object.entries(like).every(([k, v]) => typeof r[k as keyof T] === typeof v));
  } catch {
    return [];
  }
}

export const readOwed = (shelf: TokenShelf) => rows<Owed>(shelf, OWED_KEY, { url: "", refresh: "", since: 0 });

const listed = (d: Kept) => rows(d.shelf, LIST_KEY, { id: "", url: "" });

/** A token goes only to the server it is from, and never in the clear to another computer. */
const itsOwn = (id: string, url: string) => id === sourceId(url) && /^(https:|http:\/\/(localhost|127\.0\.0\.1|\[::1\])(:|\/|$))/.test(url);

export const keepOwed = (shelf: TokenShelf, list: Owed[]) => keep(shelf, OWED_KEY, list.length ? JSON.stringify(list) : null);

export const dropPending = (d: Kept) => keep(d.tab ?? d.shelf, PENDING_KEY, null);

/**
 * Makes account the one the list belongs to. True when it was another's, whose things have to go. The sign-outs that one
 * still owes go here: nobody else keeps a token of theirs.
 */
export function takeList(d: Kept, account: string): boolean {
  const owner = read(d.shelf, ACCOUNT_KEY);
  if (owner !== account) keep(d.shelf, ACCOUNT_KEY, account);
  const others = !!owner && owner !== account;
  if (others) keepOwed(d.shelf, []);
  return others;
}

function dropTokens(d: Kept): void {
  for (const id of keptTokens(d.shelf)) dropToken(d.shelf, id);
  dropPending(d);
}

/** The home account signed out: every sign-in ends here, and is noted for its server to hear of. */
export function endKept(d: Kept, now: number): void {
  const left = listed(d).flatMap(({ id, url }) => {
    const refresh = read(d.shelf, TOKEN_PREFIX + id);
    return refresh && itsOwn(id, url) ? [{ url, refresh, since: now }] : [];
  });
  if (left.length) keepOwed(d.shelf, [...readOwed(d.shelf), ...left]);
  dropTokens(d);
}

/** This server lets its web app reach no other: nothing of them stays but the list. */
export function closeKept(d: Kept): void {
  for (const { id } of listed(d)) forgetWords(id);
  keepOwed(d.shelf, []);
  dropTokens(d);
}

/** Keep a replacement home's list in place: copying it would need space in a full browser. */
export function forgetKept(d: Kept, replacement?: string): void {
  dropTokens(d);
  keep(d.shelf, HOME_NAME_KEY, null);
  if (!replacement) return keep(d.shelf, LIST_KEY, null);
  // If storage still shows an old sign-in, stop before the page adopts the new home.
  if (keptTokens(d.shelf).length || read(d.tab ?? d.shelf, PENDING_KEY)) throw new Error("Source sign-out incomplete");
  const owner = read(d.shelf, ACCOUNT_KEY);
  if (owner && owner !== replacement) {
    keepOwed(d.shelf, []);
    // Let a refusal stop the switch: takeList would otherwise drop the old owner's list.
    d.shelf.removeItem(ACCOUNT_KEY);
  }
}
