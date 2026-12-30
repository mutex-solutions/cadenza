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
let last = Number(load(LAST) ?? 0);
const listeners = new Set<() => void>();
const changed = () => {
  for (const f of listeners) f();
};

followSetting(CHOICE, () => {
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
async function syncNow(home: Client, via: Client | null, mode?: JoinMode): Promise<void> {
  if (!choice.on || !choice.joined || !via) return;
  if (wants("appearance")) await syncAppearance(via, mode);
  if (wants("notifications")) await notifications(home, via);
  if (await syncsNotes(via)) await syncNotes(via);
  last = Date.now();
  save(LAST, String(last));
  changed();
}

async function syncAppearance(client: Client, mode?: JoinMode) {
  const out = await syncCategory(client, "appearance", appearanceValues(), stamps(), "browser", mode);
  applying = true;
  try {
    applyAppearance(out.apply);
  } finally {
    applying = false;
  }
  before = appearanceValues();
  save(STAMPS, JSON.stringify(out.stamps));
}

async function syncNotes(client: Client) {
  const { apply, stamps: next } = await syncCategory(client, "notes", noteValues(), stamps(NOTES_STAMPS), "browser");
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
async function notifications(home: Client, via: Client) {
  const out = await syncNotifications(
    home,
    { stamps: stamps(NOTIFY_STAMPS), seen: loadJSON<Values>(NOTIFY_SEEN) ?? undefined },
    "browser",
    Date.now(),
    via,
  );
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
  try {
    for (const [category, local] of await localValues(home, via)) {
      if (asksWhose(first, local, await fetchSynced(via, category))) return true;
    }
    await join(home, via);
    return false;
  } catch (e) {
    if (choice === starting) setSyncChoice({ ...starting, on: false });
    throw e;
  }
}

/** join answers the first-time question: use the settings from the other devices, or this browser's. */
export async function join(home: Client, via: Client, mode?: JoinMode): Promise<void> {
  const now = Date.now();
  for (const [category, local] of await localValues(home, via)) {
    const key = { appearance: STAMPS, notifications: NOTIFY_STAMPS, notes: NOTES_STAMPS }[category];
    const joined = joinStamps(mode ?? "theirs", local, await fetchSynced(via, category), stamps(key), now);
    if (category === "notes") keepNotesStart(joined);
    save(key, JSON.stringify(joined));
    if (category === "notifications") save(NOTIFY_SEEN, JSON.stringify(local));
  }
  setSyncChoice({ ...choice, on: true, joined: true });
  await syncNow(home, via, mode);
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
  let timer: ReturnType<typeof setTimeout> | undefined;
  const now = () => syncNow(client, syncClient(client, sources)).catch(() => undefined);
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => void now(), 1500);
  };
  let reachable = !!syncClient(client, sources);
  const offSources = sources.subscribe(() => {
    const was = reachable;
    reachable = !!syncClient(client, sources);
    if (reachable && !was) soon();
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
    offSources();
    for (const f of off) f();
    window.removeEventListener("focus", onFocus);
  };
}

export function setSyncChoice(next: SyncChoice) {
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
  choice = parseSyncChoice(null);
  last = 0;
  changed();
}

const subscribe = (f: () => void) => {
  listeners.add(f);
  return () => listeners.delete(f);
};
let snap = { choice, last };
/** The sync choice and when it last synced; re-renders when either changes. */
export function useSyncChoice(): { choice: SyncChoice; last: number } {
  return useSyncExternalStore(subscribe, () => {
    if (snap.choice !== choice || snap.last !== last) snap = { choice, last };
    return snap;
  });
}
