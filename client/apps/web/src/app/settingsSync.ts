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
  notificationsWait,
  onSettingsSaved,
  parseSyncChoice,
  serverHas,
  stampChanges,
  syncCategory,
  syncNotifications,
  toSynced,
  type JoinMode,
  type SyncChoice,
  type Values,
} from "@cadenza/app-state";
import { onLookChange } from "../theme/look.ts";
import { everythingSeenPref, keepNotesStart, NOTES_STAMPS, notesStartPref } from "./notePrefs.ts";
import {
  type Category,
  HERE,
  appearanceValues,
  keepPrefs,
  keptPrefs,
  load,
  loadJSON,
  noteValues,
  NOTIFY_SEEN,
  NOTIFY_STAMPS,
  save,
  STAMPS,
  stamps,
} from "./settingsHere.ts";
import { showsSending } from "./notificationShows.ts";
import { SIGNED_IN, write } from "./kept.ts";
import { type Kept, type Session, type Stored, waits } from "./syncSession.ts";
import { compareOwner, isNamed, ownerOf, syncSourceId, type SyncSources } from "./syncOwner.ts";
import { followSetting, readingOtherTab } from "./otherTabs.ts";
import { textSizePref } from "./prefs.ts";

/** The name of this kind of client beside each value it syncs. */
const BY = "browser";
const CHOICE = "cadenza.settings-sync";
const LAST = "cadenza.settings-sync.last";

let choice: SyncChoice = parseSyncChoice(load(CHOICE));
/** Whose settings went through each source last, by its address: anybody else there is asked first. */
let people: Record<string, string> = {};
/** The source where sync went off by itself, until the switch is used again. */
let stoppedAt: string | undefined;

const owner = () => ownerOf(choice.through);
/** Whether sync waits for its person at the other source, and this browser doesn't know who is signed in there. */
const unnamed = () => !!session.owner && compareOwner(session.owner, owner()) === "nobody";
const current = (start: Session) => session === start && start.signed === load(SIGNED_IN) && (!start.owner || start.owner === owner());
function resume(): Session {
  const kept = loadJSON<Kept>(CHOICE);
  const stored: Stored = { ...kept?.pending, owner: kept?.owner ?? kept?.pending?.owner };
  // Another tab may have changed it, and this one not have heard yet.
  if (kept) choice = parseSyncChoice(load(CHOICE));
  people = { ...kept?.people };
  if (stored.owner) people[choice.through] = stored.owner;
  stoppedAt = kept?.stoppedAt;
  const signed = load(SIGNED_IN);
  const here = owner();
  let moved = false;
  if (stored.owner && stored.owner !== here) {
    const now = compareOwner(stored.owner, here);
    if (now === "other account") return { signed, owner: stored.owner };
    // Nobody is signed in at the source yet: nothing syncs, and an answer waits.
    if (now === "nobody") return { ...stored, signed };
    if (now === "someone else") {
      // Someone else's settings are there: sync is off until it is turned on for them, and whose to use is asked again.
      if (choice.on) stoppedAt = choice.through;
      choice = { ...choice, on: false, joined: false };
      remember({});
      return { signed };
    }
    stored.owner = here;
    moved = true;
  } else if (!stored.owner && choice.joined && isNamed(here)) {
    // Kept by a version that didn't say whose it is: it is taken for the person's who is there.
    stored.owner = here;
    moved = true;
  }
  if (stored.answers && "sources" in stored.answers) {
    delete stored.answers.sources;
    moved = true;
  }
  if (moved) remember(stored);
  return { ...stored, signed };
}
function remember(start = session) {
  const { answers, prepare, owner, later } = start;
  const pending = waits(start) || later?.length ? { answers, prepare, owner, later } : undefined;
  if (owner) people[choice.through] = owner;
  save(CHOICE, JSON.stringify({ ...choice, owner, pending, people, stoppedAt }));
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

/** The client of the source synced through: this server's own, or none while this browser isn't signed in to it. */
export function syncClient(home: Client, sources: SyncSources, through = choice.through): Client | null {
  if (!through) return home;
  const id = syncSourceId(through, sources);
  return (id && sources.scope(id)?.client) || null;
}

const CATEGORIES: Category[] = ["appearance", "notifications", "notes"];

const waitingForChoice = (home: Client) => notificationsWait(home) || showsSending(home).waits();

/** syncNow sends this browser's chosen settings, or only one category, and applies what's newer on the source synced through. */
async function syncNow(home: Client, via: Client | null, only?: Category) {
  if (!choice.on || !choice.joined || session.joining || !via) return false;
  const start = session;
  if (!current(start)) return false;
  // A retry starts its own notification round on success, even if appearance is still syncing.
  const retrying = !only && showsSending(home).kept();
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
  let waiting = false;
  for (const category of CATEGORIES) {
    if (!wants(category) || (only && category !== only) || !(await hasCategory(category, via, start))) continue;
    // Until a choice to show less gets through, the server can still say Everything. Its save starts its own round.
    if (category === "notifications" && (retrying || waitingForChoice(home))) {
      waiting = true;
      continue;
    }
    if (!current(start) || !(await syncOne(category, home, via, start))) return false;
  }
  if (waiting || !current(start)) return false;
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
 * that differ from this browser's (later), it answers true and nothing syncs until join gets the answer. It answers
 * "empty" when it holds none, but the account there isn't the one of last time. Otherwise it joins at once.
 */
export async function turnOn(home: Client, via: Client, through = choice.through): Promise<boolean | "empty"> {
  const start = session;
  const who = ownerOf(through);
  const first = !choice.joined || choice.through !== through || (!!start.owner && start.owner !== who);
  // Whose settings synced until now doesn't matter: this starts anew, for the person who is there.
  const still = () => session === start && start.signed === load(SIGNED_IN) && who === ownerOf(through);
  for (const [category, local] of await localValues(home, via)) {
    if (!still()) return false;
    const remote = await fetchSynced(via, category);
    if (!still()) return false;
    if (asksWhose(first, local, remote)) return true;
  }
  if (!still()) return false;
  const before = people[through];
  if (before && compareOwner(before, who) !== "same") return "empty";
  await join(home, via, undefined, undefined, undefined, through);
  return false;
}

/**
 * addCategory syncs one more category, beside those that already sync. When the source holds other settings of it, it
 * answers true and leaves everything as it was, until join gets the answer for it. While an earlier answer waits, the
 * category waits too, and useSyncChoice says when it is its turn.
 */
export async function addCategory(home: Client, via: Client | null, added: Category): Promise<boolean> {
  // An earlier answer that still waits comes first: joining prepares only the added category.
  if (waits(session) || unnamed() || !via || (session.later?.length && session.later[0] !== added)) {
    if (!session.later?.includes(added)) askLater([...(session.later ?? []), added]);
    if (!via || !(await syncNow(home, via)) || session.later?.[0] !== added) return false;
  }
  dropLater(added);
  const start = session;
  if (!current(start)) return false;
  for (const [category, local] of await localValues(home, via, [added])) {
    if (asksWhose(false, local, await fetchSynced(via, category))) return session === start;
  }
  if (session === start) await join(home, via, undefined, undefined, added);
  return false;
}

function askLater(later: Category[]) {
  session.later = later.length ? later : undefined;
  remember();
  changed();
}

/** The category isn't waiting for its question any more: it is asked now, or was turned off again. */
export function dropLater(c: Category) {
  if (session.later?.includes(c)) askLater(session.later.filter((x) => x !== c));
}

/** join answers the question whose settings to use, the other devices' or this browser's; added: only for this category. */
export async function join(home: Client, via: Client, mode?: JoinMode, attempt?: symbol, added?: Category, through = choice.through) {
  const { later } = session;
  const others = choice.categories.filter((c) => c !== added);
  const categories = added ? [...others, added] : others;
  const was = { appearance: stamps(STAMPS), notifications: stamps(NOTIFY_STAMPS), notes: stamps(NOTES_STAMPS) };
  choice = { ...choice, through, on: true, joined: true, categories };
  stoppedAt = undefined;
  // Keep the answer before the first read: the source may be away already.
  session = {
    later,
    attempt,
    signed: load(SIGNED_IN),
    owner: owner(),
    prepare: { mode: mode ?? "theirs", added, was, now: Date.now() },
    answers: mode ? Object.fromEntries((added ? [added] : CATEGORIES.filter(wants)).map((c) => [c, mode])) : undefined,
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
  let reachable = syncClient(client, sources);
  // A page that is turning sync on already goes on with its session. A choice kept without its person gets one here.
  if (!current(session) || (choice.joined && !session.owner && !waits(session))) session = resume();
  let person = owner();
  before = appearanceValues();
  notesBefore = noteValues();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const now = () => syncNow(client, syncClient(client, sources)).catch(() => undefined);
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => void now(), 1500);
  };
  const followChoice = () => {
    reachable = syncClient(client, sources);
    person = owner();
  };
  listeners.add(followChoice);
  const offSources = sources.subscribe(() => {
    const [was, before] = [reachable, person];
    followChoice();
    if (reachable !== was || person !== before) {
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
    if (sent < made && !waitingForChoice(client)) sendPrefs(syncClient(client, sources));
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
  const { prepare, later } = session;
  // Still the same choice, so still the same person's.
  const same = next.joined && choice.through === next.through;
  session = stays
    ? { later, answers, owner: session.owner, prepare: prepare?.added && !next.categories.includes(prepare.added) ? undefined : prepare }
    : { owner: same ? session.owner : undefined };
  session.signed = load(SIGNED_IN);
  // Choosing another source while sync is off is not using the switch.
  if (next.on || next.through === choice.through) stoppedAt = undefined;
  choice = next;
  remember();
  changed();
}

/** Someone else uses this browser now: sync is off, and nothing the last person's settings said is left to send. */
export function forgetSync() {
  for (const k of [CHOICE, STAMPS, LAST, NOTIFY_STAMPS, NOTIFY_SEEN, NOTES_STAMPS]) write(k, null);
  session = { signed: load(SIGNED_IN) };
  choice = parseSyncChoice(null);
  people = {};
  stoppedAt = undefined;
  last = 0;
  changed();
}

const subscribe = (f: () => void) => {
  listeners.add(f);
  return () => listeners.delete(f);
};
const NONE: Category[] = [];
const view = () => ({
  choice,
  last,
  completed: session.completed,
  later: session.later ?? NONE,
  settled: !waits(session),
  unnamed: unnamed(),
  stoppedAt,
});
let snap = view();
/**
 * The sync choice, last sync time and the answer that finished in this session. later: categories whose question comes
 * once settled, when no answer waits. unnamed: sync waits until the person signs in at the source again. stoppedAt: the
 * source where it went off by itself.
 */
export function useSyncChoice(): typeof snap {
  return useSyncExternalStore(subscribe, () => {
    const now = view();
    if ((Object.keys(now) as (keyof typeof now)[]).some((k) => snap[k] !== now[k])) snap = now;
    return snap;
  });
}
