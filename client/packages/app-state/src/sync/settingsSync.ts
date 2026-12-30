import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { saveNotificationChanges } from "../notifications/preferences.ts";
import { syncedShows, withShows } from "../notifications/shows.ts";

/**
 * Settings sync through one chosen source: the newest value of each key wins.
 * Credentials never go in: callers pass only plain settings.
 */

/** "notes" only on a server with the feature "notes": an older one refuses it. */
export type SyncCategory = "appearance" | "notifications" | "sources" | "notes";

const CATEGORIES: SyncCategory[] = ["appearance", "notifications", "sources", "notes"];

/** When each local setting last changed (ms), by key. */
export type Stamps = Record<string, number>;

/** Plain settings by key; values are JSON. */
export type Values = Record<string, unknown>;

/** One stored setting on the sync source. */
interface SyncedValue {
  v: unknown;
  t: number;
  by?: string;
}

/** One category as the sync source holds it, by key. */
export type SyncedDoc = Record<string, SyncedValue>;

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/**
 * Records now for every key whose value differs from before. A change is always stamped later than
 * the value it replaces, so it wins even within the same millisecond or after a device whose clock runs ahead.
 */
export function stampChanges(before: Values, after: Values, stamps: Stamps, now: number): Stamps {
  const out = { ...stamps };
  for (const k of Object.keys(after)) {
    if (!same(before[k], after[k])) out[k] = Math.max(now, (stamps[k] ?? 0) + 1);
  }
  return out;
}

/**
 * Records now for what the person changed, as stampChanges does. `bySync` names the values sync is setting: a change to
 * just that value is sync's, and is told once; any other change of the key is the person's.
 */
export function stampOwnChanges(before: Values, after: Values, stamps: Stamps, bySync: Values, now: number): Stamps {
  const mine = { ...after };
  for (const k of Object.keys(after)) {
    if (same(before[k], after[k])) continue;
    if (k in bySync && same(bySync[k], after[k])) mine[k] = before[k];
    delete bySync[k];
  }
  return stampChanges(before, mine, stamps, now);
}

/** The stamps after a round of sync that began with `start`: what was stamped here meanwhile (`now`) stays the newest. */
export function newerStamps(start: Stamps, now: Stamps, synced: Stamps): Stamps {
  const out = { ...synced };
  for (const [k, t] of Object.entries(now)) {
    if (t > (start[k] ?? 0)) out[k] = Math.max(t, (synced[k] ?? 0) + 1);
    else out[k] ??= t;
  }
  return out;
}

/** What one round of sync found: values to apply here, and the stamps after applying them. */
export interface SyncResult {
  apply: Values;
  stamps: Stamps;
}

/**
 * Merges this client's stamped values with the source's and returns what to apply here.
 * Keys never stamped here go with stamp 0, so a client that just joined takes what the others chose.
 */
export async function syncCategory(
  client: Client,
  category: SyncCategory,
  local: Values,
  stamps: Stamps,
  by: string,
  join?: JoinMode,
): Promise<SyncResult> {
  const settings: Record<string, { v: unknown; t: number; by: string }> = {};
  for (const [k, v] of Object.entries(local)) settings[k] = { v, t: stamps[k] ?? 0, by };
  const merged = await client.call("synced-settings-merge", { params: { category }, body: { settings } });
  return mergeAnswer(merged.settings, local, stamps, join);
}

/** Picks, from the source's merged settings, what to apply here. */
function mergeAnswer(merged: SyncedDoc, local: Values, stamps: Stamps, join?: JoinMode): SyncResult {
  const apply: Values = {};
  const out = { ...stamps };
  for (const [k, m] of Object.entries(merged)) {
    // The server keeps its value on a tie. A chosen default and the joining client both have stamp zero.
    const stamp = stamps[k] ?? 0;
    const chosenDefault = join === "theirs" && stamp === 0 && m.t === 0;
    if ((m.t > stamp || chosenDefault) && !same(m.v, local[k])) apply[k] = m.v;
    if (m.t > (out[k] ?? 0)) out[k] = m.t;
  }
  return { apply, stamps: out };
}

/** Reads what the source already holds for one category. */
export async function fetchSynced(client: Client, category: SyncCategory): Promise<SyncedDoc> {
  return (await client.call("synced-settings", { params: { category } })).settings;
}

/** The first-time answer: keep what the other devices synced, or replace it with this device's settings. */
export type JoinMode = "theirs" | "mine";

/**
 * Whether turning sync on must ask whose settings to use: the first time through a source, as soon as it holds one
 * of these settings; after that, only when one differs from this device's.
 */
export function asksWhose(first: boolean, local: Values, remote: SyncedDoc): boolean {
  return Object.entries(remote).some(([k, m]) => k in local && (first || !same(m.v, local[k])));
}

/**
 * The stamps to sync with the first time: "theirs" lets every value the source holds win; "mine" makes every
 * value here the newest. Sources are always combined: pass "mine" for them, so nothing listed here is removed.
 */
export function joinStamps(mode: JoinMode, local: Values, remote: SyncedDoc, stamps: Stamps, now: number): Stamps {
  const out = { ...stamps };
  for (const k of Object.keys(local)) {
    // A removal is as old as it is: made new, it would win over a device that added the source again since.
    if (isRemoved(local[k])) continue;
    if (mode === "mine") out[k] = Math.max(now, (stamps[k] ?? 0) + 1);
    else if (k in remote) out[k] = 0;
  }
  return out;
}

/** A source as it syncs: its address and name, or a removal. Sign-ins never go in. */
export type SyncedSource = { url: string; name: string } | { removed: true };

export const isRemoved = (v: unknown): v is { removed: true } =>
  typeof v === "object" && v !== null && (v as { removed?: unknown }).removed === true;

/**
 * The source list as synced values, one key per source id. A key this client has stamped but no longer lists is a
 * removal, so it reaches the other devices instead of coming back from them. One kept here after another device
 * removed it stays a removal, whatever changes about it here.
 */
export function sourceEntries(
  list: { id: string; url: string; addedAs?: string; name: string; removedElsewhere?: true }[],
  stamps: Stamps,
): Values {
  const out: Values = {};
  for (const k of Object.keys(stamps)) out[k] = { removed: true } satisfies SyncedSource;
  for (const s of list)
    out[s.id] = (s.removedElsewhere ? { removed: true } : { url: s.addedAs ?? s.url, name: s.name }) satisfies SyncedSource;
  return out;
}

/** Stamps every listed source this client has never stamped with 0, so removing it later becomes a removal. */
export function knowSources(list: { id: string }[], stamps: Stamps): Stamps {
  const out = { ...stamps };
  for (const s of list) out[s.id] ??= 0;
  return out;
}

/** Notification choices as synced values: each kind, what shows and quiet hours are their own keys. Private titles say what shows to older apps. */
export function notificationValues(s: NotificationSettings): Values {
  return {
    question: s.question,
    review: s.review,
    request: s.request,
    publish: s.publish,
    ...(s.shows !== undefined && { shows: s.shows }),
    private_titles: s.private_titles,
    quiet: s.quiet,
  };
}

/**
 * Applies synced notification values over current settings; anything malformed is skipped.
 * @internal Exported for its tests.
 */
export function withNotifications(s: NotificationSettings, apply: Values): NotificationSettings {
  const out = withShows(s, syncedShows(s, apply.shows, apply.private_titles));
  for (const k of ["question", "review", "request", "publish"] as const) {
    if (typeof apply[k] === "boolean") out[k] = apply[k];
  }
  const q = apply.quiet as NotificationSettings["quiet"] | undefined;
  if (q && typeof q === "object" && typeof q.on === "boolean" && typeof q.start === "string" && typeof q.end === "string") {
    out.quiet = { on: q.on, start: q.start, end: q.end, tz: typeof q.tz === "string" ? q.tz : s.quiet.tz };
  }
  return out;
}

/** What a client keeps between notification syncs: its stamps, and the choices the last sync saw. */
interface NotifySyncState {
  stamps: Stamps;
  seen?: Values;
}

/**
 * Syncs the notification choices kept on the server the client talks to, through the sync source (the same server
 * unless another is given). They change in Settings → Notifications, not here, so whatever differs from what the
 * last sync saw is stamped as changed now.
 */
export async function syncNotifications(
  client: Client,
  state: NotifySyncState,
  by: string,
  now: number,
  through: Client = client,
): Promise<NotifySyncState> {
  const current = await client.call("notification-settings");
  const values = notificationValues(current);
  // A choice this app or its server didn't have at the last sync is nobody's change.
  const own = state.seen ? stampChanges({ ...values, ...state.seen }, values, state.stamps, now) : state.stamps;
  const out = await syncCategory(through, "notifications", values, own, by);
  const synced = withNotifications(current, out.apply);
  if (Object.keys(out.apply).length) await saveNotificationChanges(client, current, synced);
  // Not what the save answered: a change made meanwhile isn't on the source yet, so the next sync must find it new.
  return { stamps: out.stamps, seen: notificationValues(synced) };
}

/** The choices a client keeps about sync itself; they never sync. */
export interface SyncChoice {
  on: boolean;
  /** The source synced through (its address); the web app's own server when empty. */
  through: string;
  categories: SyncCategory[];
  /** False until the first-time question (theirs or mine) is answered for this source; nothing syncs before. */
  joined: boolean;
}

export const SYNC_OFF: SyncChoice = { on: false, through: "", categories: CATEGORIES, joined: false };

/** Reads a stored choice, falling back to off. */
export function parseSyncChoice(raw: string | null): SyncChoice {
  if (!raw) return SYNC_OFF;
  try {
    const v = JSON.parse(raw) as Partial<SyncChoice>;
    const cats = Array.isArray(v.categories) ? v.categories.filter((c): c is SyncCategory => CATEGORIES.includes(c)) : SYNC_OFF.categories;
    const on = v.on === true;
    // A choice saved before the first-time question existed had already synced.
    const joined = typeof v.joined === "boolean" ? v.joined : on;
    return { on, through: typeof v.through === "string" ? v.through : "", categories: cats, joined };
  } catch {
    return SYNC_OFF;
  }
}
