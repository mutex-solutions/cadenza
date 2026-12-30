/**
 * Settings sync for this browser: when on, its appearance, notification choices and how notes start are kept on the source it syncs
 * through (its own server, or another source it is signed in to), the newest value of each setting winning.
 * Sign-ins never sync; the choice and the stamps stay on this browser.
 */
import { useSyncExternalStore } from "react";
import type { Client } from "@cadenza/app-transport";
import {
  asksWhose,
  fetchSynced,
  joinStamps,
  newerStamps,
  notificationValues,
  parseSyncChoice,
  serverHas,
  stampChanges,
  syncCategory,
  syncNotifications,
  type JoinMode,
  type Stamps,
  type SyncChoice,
  type Values,
} from "@cadenza/app-state";
import { knownLook } from "@cadenza/tokens";
import { currentLook, onLookChange, setLook } from "../theme/look.ts";
import { everythingSeenPref, keepNotesStart, NOTES_STAMPS, notesStartPref } from "./notePrefs.ts";
import { followSetting, readingOtherTab } from "./otherTabs.ts";
import { textSizePref } from "./prefs.ts";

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
// A first answer belongs to one choice and source, including automatic retries until appearance succeeds.
interface Session {
  answer?: JoinMode;
  attempt?: symbol;
  completed?: symbol;
  joining?: boolean;
}
let session: Session = {};
let last = Number(load(LAST) ?? 0);
const listeners = new Set<() => void>();
const changed = () => {
  for (const f of listeners) f();
};

followSetting(CHOICE, () => {
  session = {};
  choice = parseSyncChoice(load(CHOICE));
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

type Category = "appearance" | "notifications" | "notes";
const wants = (c: Category) => choice.categories.includes(c);
/** A server from before notes refuses their group. */
const syncsNotes = async (via: Client) => wants("notes") && (await serverHas(via, "notes"));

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

/** syncNow sends this browser's chosen settings and applies what's newer on the source synced through. */
async function syncNow(home: Client, via: Client | null) {
  if (!choice.on || !choice.joined || session.joining || !via) return false;
  const start = session;
  if (wants("appearance") && !(await syncAppearance(via, start))) return false;
  if (start !== session) return false;
  if (wants("notifications")) await notifications(home, via, start);
  if (start !== session) return false;
  if ((await syncsNotes(via)) && start === session) await syncNotes(via, start);
  if (start !== session) return false;
  if (start.attempt) start.completed = start.attempt;
  last = Date.now();
  save(LAST, String(last));
  changed();
  return true;
}

async function syncAppearance(client: Client, start: Session) {
  const { answer } = start;
  const sent = stamps();
  const out = await syncCategory(client, "appearance", appearanceValues(), sent, "browser", answer);
  if (start !== session || start.answer !== answer) return false;
  delete start.answer;
  // Keep edits made while waiting, but still take the source's other settings.
  const latest = stamps();
  for (const key of Object.keys(out.apply)) {
    if ((latest[key] ?? 0) > (sent[key] ?? 0)) delete out.apply[key];
  }
  applying = true;
  try {
    applyAppearance(out.apply);
  } finally {
    applying = false;
  }
  before = appearanceValues();
  save(STAMPS, JSON.stringify(newerStamps(sent, latest, out.stamps)));
  return true;
}

async function syncNotes(client: Client, start: Session) {
  const { apply, stamps: next } = await syncCategory(client, "notes", noteValues(), stamps(NOTES_STAMPS), "browser");
  if (start !== session) return;
  applying = true;
  try {
    if (apply.notes_start === "owner" || apply.notes_start === "level") notesStartPref.set(apply.notes_start);
    if (typeof apply.everything_seen === "boolean") everythingSeenPref.set(apply.everything_seen);
    keepNotesStart(next);
  } finally {
    applying = false;
  }
  notesBefore = noteValues();
  save(NOTES_STAMPS, JSON.stringify(next));
}

// Notification choices stay on this browser's own server; only their synced copy is on the other source.
async function notifications(home: Client, via: Client, start: Session) {
  const out = await syncNotifications(
    home,
    { stamps: stamps(NOTIFY_STAMPS), seen: loadJSON<Values>(NOTIFY_SEEN) ?? undefined },
    "browser",
    Date.now(),
    via,
  );
  if (start !== session) return;
  save(NOTIFY_SEEN, JSON.stringify(out.seen));
  save(NOTIFY_STAMPS, JSON.stringify(out.stamps));
}

/**
 * turnOn turns sync on through via. When that source already holds settings (the first time through it), or ones
 * that differ from this browser's (later), it answers true and nothing syncs until join gets the answer; otherwise
 * it joins at once.
 */
export async function turnOn(home: Client, via: Client): Promise<boolean> {
  const first = !choice.joined;
  const starting = { ...choice, on: true, joined: false };
  setSyncChoice(starting);
  const start = session;
  try {
    for (const [category, local] of await localValues(home, via)) {
      if (session !== start) return false;
      const remote = await fetchSynced(via, category);
      if (session !== start) return false;
      if (asksWhose(first, local, remote)) return true;
    }
    if (session === start) await join(home, via);
    return false;
  } catch (e) {
    if (session === start) setSyncChoice({ ...starting, on: false });
    throw e;
  }
}

/** join answers the first-time question: use the settings from the other devices, or this browser's. */
export async function join(home: Client, via: Client, mode?: JoinMode, attempt?: symbol) {
  // A deliberate retry replaces the previous answer before focus can retry it.
  if (mode) session = {};
  const start = session;
  start.joining = true;
  try {
    if (!(await prepareJoin(home, via, start, mode)) || session !== start) return false;
  } finally {
    delete start.joining;
  }
  setSyncChoice({ ...choice, on: true, joined: true });
  if (attempt) session.attempt = attempt;
  if (mode && wants("appearance")) session.answer = mode;
  return syncNow(home, via);
}

async function prepareJoin(home: Client, via: Client, start: Session, mode: JoinMode = "theirs") {
  const look = stamps();
  const now = Date.now();
  for (const [category, local] of await localValues(home, via)) {
    if (session !== start) return false;
    const key = { appearance: STAMPS, notifications: NOTIFY_STAMPS, notes: NOTES_STAMPS }[category];
    const remote = await fetchSynced(via, category);
    if (session !== start) return false;
    const joined = joinStamps(mode, local, remote, category === "appearance" ? look : stamps(key), now);
    if (category === "notes") keepNotesStart(joined);
    save(key, JSON.stringify(category === "appearance" ? newerStamps(look, stamps(), joined) : joined));
    if (category === "notifications") save(NOTIFY_SEEN, JSON.stringify(local));
  }
  return true;
}

/** syncThrough chooses the source to sync through (its address, "" for this server); it asks again whose settings to keep. */
export function syncThrough(through: string, on = choice.on) {
  setSyncChoice({ ...choice, on, through, joined: false });
}

async function localValues(client: Client, via: Client): Promise<[Category, Values][]> {
  const out: [Category, Values][] = [];
  if (wants("appearance")) out.push(["appearance", appearanceValues()]);
  if (wants("notifications")) out.push(["notifications", notificationValues(await client.call("notification-settings"))]);
  if (await syncsNotes(via)) out.push(["notes", noteValues()]);
  return out;
}

/**
 * startSettingsSync follows changes and syncs on start, after a change, when the tab comes back and when the source
 * synced through is signed in again.
 */
export function startSettingsSync(client: Client, sources: SyncSources): () => void {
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
      session = {};
      if (reachable) soon();
    }
  });
  const chosen = () => {
    track();
    if (!applying && !readingOtherTab) soon();
  };
  const off = [onLookChange(chosen), ...[textSizePref, notesStartPref, everythingSeenPref].map((p) => p.subscribe(chosen))];
  const onFocus = () => void now();
  window.addEventListener("focus", onFocus);
  void now();
  return () => {
    clearTimeout(timer);
    session = {};
    listeners.delete(followChoice);
    offSources();
    for (const f of off) f();
    window.removeEventListener("focus", onFocus);
  };
}

export function setSyncChoice(next: SyncChoice) {
  session = {};
  choice = next;
  save(CHOICE, JSON.stringify(next));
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
  session = {};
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
