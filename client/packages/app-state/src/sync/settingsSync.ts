import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { notificationTurn, settingsSaved, settledSettings, unchanged } from "../notifications/choices.ts";
import { saveNotificationChanges } from "../notifications/preferences.ts";
import { showsMore, showsNow, syncedShows, withShows } from "../notifications/shows.ts";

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

/** What notifications show is one choice under two names: the second is what older apps know. */
const SHOWS = ["shows", "private_titles"];

/** stampChanges for choices that are only compared now and then: both names of what notifications show get one stamp. */
function stampChoices(before: Values, after: Values, stamps: Stamps, now: number): Stamps {
  const out = stampChanges(before, after, stamps, now);
  const both = SHOWS.filter((k) => k in after);
  if (both.some((k) => out[k] !== stamps[k])) for (const k of both) out[k] = Math.max(...both.map((x) => out[x] ?? 0));
  return out;
}

/** What a client keeps between syncs of choices it only sees now and then: its stamps, and what it saw last. */
export interface SeenChoices {
  stamps: Stamps;
  seen?: Values;
}

/** The keys noted here since the stamps were `was`. */
const notedSince = (was: Stamps, noted: SeenChoices) => Object.keys(noted.stamps).filter((k) => (noted.stamps[k] ?? 0) > (was[k] ?? 0));

/**
 * What to keep when the server has other choices than `seen` and nobody knows since when. since: when it was last seen
 * to have them; without it each gets a time just after the value it replaces, so any choice made since then wins.
 * Showing more never takes the place of a choice to show less: that one stays in what is seen, and is what goes to the source.
 * Showing less counts from `now`, when it was found: a choice to show more that was made before and arrives late doesn't undo it.
 */
function foundChoices(seen: Values, here: NotificationSettings, stamps: Stamps, now: number, since = 0): SeenChoices {
  const before = { ...notificationValues(here), ...seen };
  const less = syncedShows(here, before.shows, before.private_titles);
  const chosen = since > 0 || SHOWS.some((k) => stamps[k]);
  const values = notificationValues(chosen && showsMore(showsNow(here), less) ? withShows(here, less) : here);
  // A choice this app or its server didn't have at the last sync is nobody's change.
  const out = stampChoices(before, values, stamps, since);
  if (showsMore(less, showsNow(here))) for (const k of SHOWS) if (k in values) out[k] = Math.max(now, out[k] ?? 0);
  return { stamps: out, seen: values };
}

/** What was sent and its stamps, with what was noted here since. was: the stamps kept when the round began. */
function withNoted(was: Stamps, sent: { local: Values; stamps: Stamps }, noted: SeenChoices): [Values, Stamps] {
  const [before, stamps] = [{ ...sent.local }, { ...sent.stamps }];
  for (const k of notedSince(was, noted)) {
    stamps[k] = Math.max(stamps[k] ?? 0, noted.stamps[k] ?? 0);
    if (noted.seen && k in noted.seen) before[k] = noted.seen[k];
  }
  return [before, stamps];
}

/**
 * The stamps when the source has answered a round that sent `sent`: what was noted here meanwhile keeps its stamp, and
 * whatever else is different by now was changed now. was: the stamps kept when the round began.
 */
export function stampMeanwhile(
  was: Stamps,
  sent: { local: Values; stamps: Stamps },
  noted: SeenChoices,
  here: Values,
  now: number,
): Stamps {
  const [before, stamps] = withNoted(was, sent, noted);
  return stampChoices(before, here, stamps, now);
}

/** What one round of sync found: values to apply here, and the stamps after applying them. */
export interface SyncResult {
  apply: Values;
  stamps: Stamps;
}

/**
 * What one round of a category needs. Every category goes through syncCategory with all of it, so none can forget the
 * first-time answer or what the person changes while the source answers.
 */
interface CategoryRound {
  local: Values;
  /** What goes to the source, when that isn't what is here. */
  sent?: Values;
  /** Keys never stamped here go with stamp 0, so a client that just joined takes what the others chose. */
  stamps: Stamps;
  by: string;
  /** The first-time answer, until this category has synced with it. */
  join: JoinMode | undefined;
  /**
   * Asked when the source has answered: the stamps as they are by then, or undefined when nobody wants this round any
   * more. apply: what the source would change here.
   */
  latest(apply: Values): Stamps | undefined | Promise<Stamps | undefined>;
}

/**
 * Stamped values as the source takes them. What notifications show here is not sent once "theirs" gave it up: a source
 * that knows only one of its two names would keep the other.
 */
export function toSynced(
  local: Values,
  stamps: Stamps,
  by: string,
  join?: JoinMode,
): Record<string, { v: unknown; t: number; by: string }> {
  const sent = Object.entries(local).filter(([k]) => join !== "theirs" || stamps[k] !== 0 || !SHOWS.includes(k));
  return Object.fromEntries(sent.map(([k, v]) => [k, { v, t: stamps[k] ?? 0, by }]));
}

/**
 * Merges this client's stamped values with the source's and returns what to apply here: nothing that was changed here
 * since the round began. Undefined when nobody wants the round any more.
 */
export async function syncCategory(client: Client, category: SyncCategory, round: CategoryRound): Promise<SyncResult | undefined> {
  const { local, sent = local, stamps, by, join } = round;
  const merged = await client.call("synced-settings-merge", {
    params: { category },
    body: { settings: toSynced(sent, stamps, by, join) },
  });
  const out = mergeAnswer(merged.settings, local, stamps, join);
  const latest = await round.latest(out.apply);
  if (!latest) return undefined;
  const newer = (k: string) => (latest[k] ?? 0) > (stamps[k] ?? 0);
  const apply = Object.fromEntries(Object.entries(out.apply).filter(([k]) => !newer(k) && !(SHOWS.includes(k) && SHOWS.some(newer))));
  return { apply, stamps: newerStamps(stamps, latest, out.stamps) };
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
    else if (k in remote || (SHOWS.includes(k) && SHOWS.some((name) => name in remote))) out[k] = 0;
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

/**
 * Notes choices the server just saved, so they have the time they were made at. Without the fields that were pressed
 * nobody knows that time. Before the first sync there is nothing to compare with, and they are nobody's change yet.
 */
export function noteNotifications(kept: SeenChoices, saved: NotificationSettings, now: number, fields?: string[]): SeenChoices {
  const values = notificationValues(saved);
  if (fields) {
    // A reply knows only the fields that were pressed. Its other values may already be old.
    const seen = { ...kept.seen };
    const stamps = { ...kept.stamps };
    const keys = new Set(fields);
    if (SHOWS.some((k) => keys.has(k))) for (const k of SHOWS) keys.add(k);
    for (const k of keys)
      if (k in values) {
        seen[k] = values[k];
        stamps[k] = Math.max(now, (stamps[k] ?? 0) + 1);
      }
    return { seen, stamps };
  }
  return kept.seen ? foundChoices(kept.seen, saved, kept.stamps, now) : kept;
}

/**
 * Syncs the notification choices kept on the server the client talks to, through the sync source (the same server
 * unless another is given). They change in Settings → Notifications, not here, so whatever differs from what the
 * last sync saw was changed at a time nobody knows (foundChoices). kept: what is kept now, or undefined when nobody
 * wants this round any more; then nothing is saved and undefined comes back.
 */
export async function syncNotifications(
  client: Client,
  kept: () => SeenChoices | undefined,
  { by, join, through = client }: Pick<CategoryRound, "by" | "join"> & { through?: Client },
): Promise<SeenChoices | undefined> {
  const was = kept();
  if (!was) return undefined;
  let fresh = unchanged(client);
  const began = Date.now();
  let current = await client.call("notification-settings");
  if (!fresh() || !kept()) return undefined;
  const local = notificationValues(current);
  const { stamps, seen: sent = local } = noteNotifications(was, current, began);
  let found: SeenChoices = { stamps, seen: sent };
  const latest = async (apply: Values) => {
    // Only what is about to be saved can undo a choice, so only then the server is asked again.
    if (kept() && Object.keys(apply).length) {
      current = await settledSettings(client);
      fresh = unchanged(client);
    }
    const noted = kept();
    if (!noted) return undefined;
    // What is different by now was changed after the round began.
    const [before, at] = withNoted(was.stamps, { local: sent, stamps }, noted);
    found = foundChoices(before, current, at, began, began);
    return found.stamps;
  };
  const out = await syncCategory(through, "notifications", { local, sent, stamps, by, join, latest });
  if (!out) return undefined;
  // Less was found here than the last sync saw. It may be the later choice, so nothing that shows more takes its place.
  const foundLess = SHOWS.some((k) => (stamps[k] ?? 0) > (was.stamps[k] ?? 0));
  if (foundLess && showsMore(showsNow(withNotifications(current, out.apply)), showsNow(current)))
    for (const k of SHOWS) delete out.apply[k];
  const synced = withNotifications(current, out.apply);
  if (Object.keys(out.apply).length) {
    const saved = await notificationTurn(client, () =>
      fresh() && kept() ? saveNotificationChanges(client, current, synced) : Promise.resolve(undefined),
    );
    if (!saved || !fresh() || !kept()) return undefined;
    settingsSaved(client, saved, true);
  }
  const noted = kept();
  if (!noted) return undefined;
  // Not what the save answered: a change made meanwhile isn't on the source yet, so the next sync must find it new.
  const seen = notificationValues(synced);
  // What was kept in what is seen stays there until the source has a newer choice.
  const newer = SHOWS.some((k) => k in out.apply || (out.stamps[k] ?? 0) > (found.stamps[k] ?? 0));
  if (!newer) for (const k of SHOWS) if (found.seen && k in found.seen) seen[k] = found.seen[k];
  for (const k of notedSince(was.stamps, noted)) if (noted.seen && k in noted.seen) seen[k] = noted.seen[k];
  return { stamps: newerStamps(was.stamps, noted.stamps, out.stamps), seen };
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
