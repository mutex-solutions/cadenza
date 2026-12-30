/**
 * Settings sync for this browser: when on, its appearance, notification choices and how notes start are kept on the source it syncs
 * through (its own server, or another source it is signed in to), the newest value of each setting winning.
 * Sign-ins never sync; the choice and the stamps stay on this browser.
 */
import { useSyncExternalStore } from "react";
import type { Client } from "@cadenza/app-transport";
import {
  askServerHas,
  asksWhose,
  fetchSynced,
  joinStamps,
  newerStamps,
  noteNotifications,
  notificationValues,
  onSettingsSaved,
  parseSyncChoice,
  serverHas,
  sourceId,
  stampChanges,
  syncCategory,
  syncNotifications,
  toSynced,
  type JoinMode,
  type SeenChoices,
  type Stamps,
  type SyncChoice,
  type Values,
} from "@cadenza/app-state";
import { knownLook } from "@cadenza/tokens";
import { currentLook, onLookChange, setLook } from "../theme/look.ts";
import { everythingSeenPref, keepNotesStart, NOTES_STAMPS, notesStartPref } from "./notePrefs.ts";
import { ACCOUNT_KEY, SIGNED_IN } from "./kept.ts";
import { personAt } from "./unsentStore.ts";
import { HOME, markOf, signInAt } from "./unsentWords.ts";
import { followSetting, readingOtherTab } from "./otherTabs.ts";
import { textSizePref } from "./prefs.ts";

/** The name of this kind of client beside each value it syncs. */
const BY = "browser";
const CHOICE = "cadenza.settings-sync";
const STAMPS = "cadenza.settings-sync.appearance";
const LAST = "cadenza.settings-sync.last";
const NOTIFY_STAMPS = "cadenza.settings-sync.notifications";
// Notification choices live on the server and change in Settings → Notifications; what the last sync saw tells
// which of them changed since.
const NOTIFY_SEEN = "cadenza.settings-sync.notifications.seen";

function load(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
function save(key: string, v: string) {
  try {
    localStorage.setItem(key, v);
  } catch {
    // storage blocked: sync holds until the page reloads
  }
}

let choice: SyncChoice = parseSyncChoice(load(CHOICE));
/** What a browser syncs; the phone also syncs its list of sources. */
export type Category = "appearance" | "notifications" | "notes";

// A first answer belongs to one choice and source, including automatic retries until its category succeeds.
interface Session {
  offered?: string;
  signed?: string | null;
  owner?: string;
  prepare?: { mode: JoinMode; added?: Category; was: Record<Category, Stamps>; now: number };
  answers?: Partial<Record<Category, JoinMode>>;
  attempt?: symbol;
  completed?: symbol;
  joining?: boolean;
}
/** The account here, the sign-in, and who that is at another source: null until somebody signs in there. */
function owner(): string {
  const source = choice.through && sourceId(choice.through);
  return JSON.stringify([load(ACCOUNT_KEY), signInAt(markOf(source || HOME)), ...(source ? [personAt(source)] : [])]);
}
const current = (start: Session) => session === start && start.signed === load(SIGNED_IN) && (!start.owner || start.owner === owner());
function resume(): Session {
  const stored = loadJSON<{ pending?: Pick<Session, "answers" | "prepare" | "owner"> }>(CHOICE)?.pending;
  const signed = load(SIGNED_IN);
  let moved = false;
  if (stored?.owner && stored.owner !== owner()) {
    const [account, , person] = JSON.parse(stored.owner) as unknown[];
    const [accountNow, , personNow] = JSON.parse(owner()) as unknown[];
    if (account !== accountNow) return { signed, owner: stored.owner };
    // Nobody is signed in at the source yet: the answer waits, and nothing syncs.
    if (personNow === null) return { ...stored, signed };
    if (person !== personNow) {
      // Someone else's settings are there: whose to use is asked again.
      choice = { ...choice, joined: false };
      remember({});
      return { signed };
    }
    stored.owner = owner();
    moved = true;
  }
  if (stored?.answers && "sources" in stored.answers) {
    delete stored.answers.sources;
    moved = true;
  }
  if (moved) remember(stored);
  return { ...stored, signed };
}
function remember(start = session) {
  const { answers, prepare, owner } = start;
  const pending = prepare || Object.keys(answers ?? {}).length ? { answers, prepare, owner } : undefined;
  save(CHOICE, JSON.stringify({ ...choice, pending }));
}
let session: Session = resume();
let last = Number(load(LAST) ?? 0);
const listeners = new Set<() => void>();
const changed = () => {
  for (const f of listeners) f();
};

followSetting(CHOICE, () => {
  choice = parseSyncChoice(load(CHOICE));
  session = resume();
  changed();
});
followSetting(LAST, () => {
  last = Number(load(LAST) ?? 0);
  changed();
});

function appearanceValues(): Values {
  const l = currentLook();
  return { appearance: l.appearance, scheme: l.scheme, font: l.font, style: l.style, textSize: textSizePref.get() };
}

function applyAppearance(v: Values) {
  const { textSize } = v;
  const look = knownLook(v);
  if (Object.keys(look).length) setLook(look);
  if (textSize === "s" || textSize === "m" || textSize === "l") textSizePref.set(textSize);
}

function loadJSON<T>(key: string): T | null {
  try {
    return JSON.parse(load(key) ?? "null") as T | null;
  } catch {
    return null;
  }
}
const stamps = (key = STAMPS): Stamps => loadJSON<Stamps>(key) ?? {};

/** The choices about notes as synced values; the phone uses the same names. */
const noteValues = (): Values => ({ notes_start: notesStartPref.get(), everything_seen: everythingSeenPref.get() });

let before = appearanceValues();
let notesBefore = noteValues();
let applying = false;
/** Records when each setting changed here, even with sync off, so turning it on later keeps the newest. */
function track() {
  if (applying) return;
  const [look, notes] = [appearanceValues(), noteValues()];
  if (!readingOtherTab) {
    save(STAMPS, JSON.stringify(stampChanges(before, look, stamps(), Date.now())));
    save(NOTES_STAMPS, JSON.stringify(stampChanges(notesBefore, notes, stamps(NOTES_STAMPS), Date.now())));
  }
  [before, notesBefore] = [look, notes];
}

const wants = (c: Category) => choice.categories.includes(c);
/** A server from before notes refuses their group. */
async function hasCategory(c: Category, via: Client, start?: Session) {
  if (c !== "notes") return true;
  if (!start?.answers?.notes) return serverHas(via, "notes");
  // No reply must leave the answer and its preparation for when the source is back.
  if (await askServerHas(via, "notes")) return true;
  if (current(start)) {
    delete start.answers.notes;
    remember();
  }
  return false;
}

/** The other sources this browser is signed in to, as sync needs them. */
export interface SyncSources {
  subscribe(f: () => void): () => void;
  getState(): { sources: { source: { id: string; url: string } }[] };
  scope(id: string): { client: Client } | undefined;
}

/** The client of the source synced through: this server's own, or none while this browser isn't signed in to it. */
export function syncClient(home: Client, sources: SyncSources, through = choice.through): Client | null {
  if (!through) return home;
  const v = sources.getState().sources.find((s) => s.source.url === through);
  return (v && sources.scope(v.source.id)?.client) ?? null;
}

const CATEGORIES: Category[] = ["appearance", "notifications", "notes"];

/** syncNow sends this browser's chosen settings, or only one category, and applies what's newer on the source synced through. */
async function syncNow(home: Client, via: Client | null, only?: Category) {
  if (!choice.on || !choice.joined || session.joining || !via) return false;
  const start = session;
  if (!current(start)) return false;
  if (start.prepare) {
    start.joining = true;
    try {
      if (!(await prepareJoin(home, via, start, start.prepare)) || !current(start)) return false;
      delete start.prepare;
      remember();
    } finally {
      delete start.joining;
    }
  }
  for (const category of CATEGORIES) {
    if (!wants(category) || (only && category !== only) || !(await hasCategory(category, via, start))) continue;
    if (!current(start) || !(await syncOne(category, home, via, start))) return false;
  }
  if (!current(start)) return false;
  if (start.attempt && !only) start.completed = start.attempt;
  last = Date.now();
  save(LAST, String(last));
  changed();
  return true;
}

/** Syncs one category, with the first answer until that succeeds. False when nobody wants this round any more. */
async function syncOne(category: Category, home: Client, via: Client, start: Session): Promise<boolean> {
  const join = start.answers?.[category];
  const wanted = () => current(start) && start.answers?.[category] === join;
  const done = await (category === "notifications" ? syncPrefs(home, via, join, wanted) : syncHere(category, via, join, wanted));
  if (done && join && wanted()) {
    delete start.answers?.[category];
    remember();
  }
  return done;
}

/** The categories kept in this browser. */
const HERE = {
  appearance: { key: STAMPS, values: appearanceValues, apply: applyAppearance },
  notes: { key: NOTES_STAMPS, values: noteValues, apply: applyNotes },
};

async function syncHere(category: keyof typeof HERE, via: Client, join: JoinMode | undefined, wanted: () => boolean) {
  const { key, values, apply } = HERE[category];
  // Edits made while waiting are kept, but the source's other settings are still taken.
  const latest = () => (wanted() ? stamps(key) : undefined);
  const out = await syncCategory(via, category, { local: values(), stamps: stamps(key), by: BY, join, latest });
  if (!out || !wanted()) return false;
  applying = true;
  try {
    apply(out.apply, out.stamps);
  } finally {
    applying = false;
  }
  [before, notesBefore] = [appearanceValues(), noteValues()];
  save(key, JSON.stringify(out.stamps));
  return true;
}

function applyNotes(v: Values, next: Stamps) {
  if (v.notes_start === "owner" || v.notes_start === "level") notesStartPref.set(v.notes_start);
  if (typeof v.everything_seen === "boolean") everythingSeenPref.set(v.everything_seen);
  keepNotesStart(next);
}

// Notification choices stay on this browser's own server; only their synced copy is on the other source.
const keptPrefs = (): SeenChoices => ({ stamps: stamps(NOTIFY_STAMPS), seen: loadJSON<Values>(NOTIFY_SEEN) ?? undefined });

function keepPrefs(k: SeenChoices) {
  if (k.seen) save(NOTIFY_SEEN, JSON.stringify(k.seen));
  save(NOTIFY_STAMPS, JSON.stringify(k.stamps));
}

async function syncPrefs(home: Client, via: Client, join: JoinMode | undefined, wanted: () => boolean) {
  const out = await syncNotifications(home, () => (wanted() ? keptPrefs() : undefined), { by: BY, join, through: via });
  if (out && wanted()) keepPrefs(out);
  return !!out;
}

/** The page is going, with a choice about notifications that no round has brought to the source: it goes by itself. */
function sendPrefs(via: Client | null) {
  const { stamps: at, seen } = keptPrefs();
  if (!current(session) || session.prepare || !via || !seen || !choice.on || !choice.joined || session.joining || !wants("notifications"))
    return;
  const body = { settings: toSynced(seen, at, BY, session.answers?.notifications) };
  void via
    .call("synced-settings-merge", { params: { category: "notifications" }, body, keepalive: true, noWait: true })
    .catch(() => undefined);
}

/**
 * turnOn turns sync on through via. When that source already holds settings (the first time through it), or ones
 * that differ from this browser's (later), it answers true and nothing syncs until join gets the answer; otherwise
 * it joins at once.
 */
export async function turnOn(home: Client, via: Client, through = choice.through): Promise<boolean> {
  const first = !choice.joined || choice.through !== through;
  const start = session;
  for (const [category, local] of await localValues(home, via)) {
    if (!current(start)) return false;
    const remote = await fetchSynced(via, category);
    if (!current(start)) return false;
    if (asksWhose(first, local, remote)) return true;
  }
  if (current(start)) await join(home, via, undefined, undefined, undefined, through);
  return false;
}

/**
 * addCategory syncs one more category, beside those that already sync. When the source holds other settings of it, it
 * answers true and leaves everything as it was, until join gets the answer for it.
 */
export async function addCategory(home: Client, via: Client, added: Category): Promise<boolean> {
  // An earlier answer that still waits comes first: joining prepares only the added category.
  if (session.prepare && !(await syncNow(home, via))) return false;
  const start = session;
  for (const [category, local] of await localValues(home, via, [added])) {
    if (asksWhose(false, local, await fetchSynced(via, category))) return session === start;
  }
  if (session === start) await join(home, via, undefined, undefined, added);
  return false;
}

/** join answers the question whose settings to use, the other devices' or this browser's; added: only for this category. */
export async function join(home: Client, via: Client, mode?: JoinMode, attempt?: symbol, added?: Category, through = choice.through) {
  const { answers } = session;
  const others = choice.categories.filter((c) => c !== added);
  const categories = added ? [...others, added] : others;
  const was = { appearance: stamps(STAMPS), notifications: stamps(NOTIFY_STAMPS), notes: stamps(NOTES_STAMPS) };
  choice = { ...choice, through, on: true, joined: true, categories };
  // Keep the answer before the first read: the source may be away already.
  session = {
    attempt,
    signed: load(SIGNED_IN),
    owner: owner(),
    prepare: { mode: mode ?? "theirs", added, was, now: Date.now() },
    answers: added ? { ...answers, [added]: mode } : mode ? Object.fromEntries(CATEGORIES.filter(wants).map((c) => [c, mode])) : undefined,
  };
  remember();
  changed();
  return syncNow(home, via);
}

async function prepareJoin(home: Client, via: Client, start: Session, { mode, added, was, now }: NonNullable<Session["prepare"]>) {
  const keys = { appearance: STAMPS, notifications: NOTIFY_STAMPS, notes: NOTES_STAMPS };
  for (const [category, local] of await localValues(home, via, added && [added], start)) {
    if (!current(start)) return false;
    const remote = await fetchSynced(via, category);
    if (!current(start)) return false;
    // What was changed here while the source was read stays the newest.
    const key = keys[category];
    const latest = stamps(key);
    const joined = newerStamps(was[category], latest, joinStamps(mode, local, remote, was[category], now));
    if (category === "notes") keepNotesStart(joined);
    save(key, JSON.stringify(joined));
    if (category === "notifications") {
      const seen = keptPrefs().seen;
      if (seen) for (const k of Object.keys(seen)) if ((latest[k] ?? 0) > (was.notifications[k] ?? 0)) local[k] = seen[k];
      save(NOTIFY_SEEN, JSON.stringify(local));
    }
  }
  return true;
}

/** syncThrough chooses the source to sync through (its address, "" for this server); it asks again whose settings to keep. */
export function syncThrough(through: string, on?: boolean) {
  if (on && choice.on && choice.joined) {
    session.offered = through;
    return;
  }
  setSyncChoice({ ...choice, on: on ?? choice.on, through, joined: false });
}

/** A source just added offered to take over. Until the question is answered the previous one stays. */
export function takeSyncSource() {
  const through = session.offered;
  delete session.offered;
  return through;
}

async function localValues(client: Client, via: Client, of = CATEGORIES.filter(wants), start?: Session): Promise<[Category, Values][]> {
  const out: [Category, Values][] = [];
  for (const c of of) {
    if (c === "notifications") out.push([c, notificationValues(await client.call("notification-settings"))]);
    else if (await hasCategory(c, via, start)) out.push([c, HERE[c].values()]);
  }
  return out;
}

/**
 * startSettingsSync follows changes and syncs on start, after a change, when the tab comes back and when the source
 * synced through is signed in again.
 */
export function startSettingsSync(client: Client, sources: SyncSources): () => void {
  if (!current(session) || (!session.answers && !session.prepare)) session = resume();
  before = appearanceValues();
  notesBefore = noteValues();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const now = () => syncNow(client, syncClient(client, sources)).catch(() => undefined);
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => void now(), 1500);
  };
  let reachable = syncClient(client, sources);
  const followChoice = () => {
    reachable = syncClient(client, sources);
  };
  listeners.add(followChoice);
  const offSources = sources.subscribe(() => {
    const was = reachable;
    reachable = syncClient(client, sources);
    if (reachable !== was) {
      session = resume();
      changed();
      if (reachable) soon();
    }
  });
  const chosen = () => {
    track();
    if (!applying && !readingOtherTab) soon();
  };
  const off = [onLookChange(chosen), ...[textSizePref, notesStartPref, everythingSeenPref].map((p) => p.subscribe(chosen))];
  // Choices about notifications: how many were made here, and how many of them a round has brought to the source.
  let [made, sent] = [0, 0];
  const offSaved = onSettingsSaved(client, (saved, bySync, fields) => {
    if (bySync || session.signed !== load(SIGNED_IN)) return;
    keepPrefs(noteNotifications(keptPrefs(), saved, Date.now(), fields));
    const mine = ++made;
    // At once, for the page may be closed next.
    syncNow(client, syncClient(client, sources), "notifications").then(
      (done) => void (done && (sent = Math.max(sent, mine))),
      () => undefined,
    );
  });
  const onLeave = () => {
    if (sent < made) sendPrefs(syncClient(client, sources));
  };
  window.addEventListener("pagehide", onLeave);
  const onFocus = () => void now();
  window.addEventListener("focus", onFocus);
  void now();
  return () => {
    clearTimeout(timer);
    session = {};
    listeners.delete(followChoice);
    offSources();
    for (const f of off) f();
    offSaved();
    window.removeEventListener("pagehide", onLeave);
    window.removeEventListener("focus", onFocus);
  };
}

export function setSyncChoice(next: SyncChoice) {
  const stays = next.on && next.joined && choice.through === next.through && !!(session.answers || session.prepare || current(session));
  const answers =
    stays && session.answers
      ? Object.fromEntries(Object.entries(session.answers).filter(([k]) => next.categories.includes(k as Category)))
      : undefined;
  const prepare = session.prepare;
  session = stays
    ? { answers, owner: session.owner, prepare: prepare?.added && !next.categories.includes(prepare.added) ? undefined : prepare }
    : {};
  session.signed = load(SIGNED_IN);
  choice = next;
  remember();
  changed();
}

/** Someone else uses this browser now: sync is off, and nothing the last person's settings said is left to send. */
export function forgetSync() {
  for (const k of [CHOICE, STAMPS, LAST, NOTIFY_STAMPS, NOTIFY_SEEN, NOTES_STAMPS]) {
    try {
      localStorage.removeItem(k);
    } catch {
      // storage blocked: nothing kept
    }
  }
  session = { signed: load(SIGNED_IN) };
  choice = parseSyncChoice(null);
  last = 0;
  changed();
}

const subscribe = (f: () => void) => {
  listeners.add(f);
  return () => listeners.delete(f);
};
let snap = { choice, last, completed: session.completed };
/** The sync choice, last sync time and the answer that finished in this session. */
export function useSyncChoice(): typeof snap {
  return useSyncExternalStore(subscribe, () => {
    const { completed } = session;
    if (snap.choice !== choice || snap.last !== last || snap.completed !== completed) snap = { choice, last, completed };
    return snap;
  });
}
