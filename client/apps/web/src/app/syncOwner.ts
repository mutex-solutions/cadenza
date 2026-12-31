/** Whose settings a browser syncs: the account here, and the person signed in at the source it syncs through. */
import type { Client } from "@cadenza/app-transport";
import { ACCOUNT_KEY, read } from "./kept.ts";
import { personAt } from "./unsentStore.ts";
import { HOME, markOf, signInAt } from "./unsentWords.ts";

/** The other sources this browser is signed in to, as sync needs them. */
export interface SyncSources {
  subscribe(f: () => void): () => void;
  getState(): { sources: { source: { id: string; url: string } }[] };
  scope(id: string): { client: Client } | undefined;
}

let known: SyncSources | undefined;

/** The id of the source at this address, which stays its own when another server had the address before. */
export function syncSourceId(through: string, sources = known): string | undefined {
  known = sources;
  return known?.getState().sources.find((s) => s.source.url === through)?.source.id;
}

type Owner = [account: string | null, signIn: string, person?: string | null];

/** The account here, the sign-in, and who that is at another source: null until somebody signs in there. */
export function ownerOf(through: string): string {
  const source = through && syncSourceId(through);
  // Without the server a tab opened with, which other tabs may not share.
  const signIn = signInAt(markOf(source || HOME)).split("|")[0] ?? "";
  const owner: Owner = [read(ACCOUNT_KEY), signIn];
  if (through) owner.push(source ? personAt(source) : null);
  return JSON.stringify(owner);
}

/** Whether an owner names everybody it is about. */
export const isNamed = (owner: string) => !(JSON.parse(owner) as Owner).includes(null);

/** Who is here now, seen from the owner sync was turned on by: "nobody" while the source has no name for them. */
export function compareOwner(owner: string, now: string): "same" | "other account" | "nobody" | "someone else" {
  const [account, , person] = JSON.parse(owner) as Owner;
  const [accountNow, , personNow] = JSON.parse(now) as Owner;
  if (account !== accountNow) return "other account";
  if (person === personNow && (owner === now || personNow !== null)) return "same";
  return personNow === null ? "nobody" : "someone else";
}
