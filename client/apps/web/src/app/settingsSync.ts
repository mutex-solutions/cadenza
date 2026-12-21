/**
 * Settings sync for this browser: when on, its appearance and notification choices are kept on its server, the
 * newest value of each setting winning. Sign-ins never sync; the choice and the stamps stay on this browser.
 */
import { useSyncExternalStore } from "react";
import type { Client } from "@cadenza/app-transport";
import {
  differsFrom,
  fetchSynced,
  joinStamps,
  notificationValues,
  parseSyncChoice,
  stampChanges,
  syncCategory,
  syncNotifications,
  type JoinMode,
  type Stamps,
  type SyncChoice,
  type Values,
} from "@cadenza/app-state";
import type { Look } from "@cadenza/tokens";
import { currentLook, onLookChange, setLook } from "../theme/look.ts";
import { applyTextSize, textSizePref } from "./prefs.ts";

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

function appearanceValues(): Values {
  const l = currentLook();
  return { appearance: l.appearance, scheme: l.scheme, font: l.font, style: l.style, textSize: textSizePref.get() };
}

function applyAppearance(v: Values) {
  const { textSize, ...look } = v;
  if (Object.keys(look).length) setLook(look as Partial<Look>);
  if (textSize === "s" || textSize === "m" || textSize === "l") {
    textSizePref.set(textSize);
    applyTextSize(textSize);
  }
}

function loadJSON<T>(key: string): T | null {
  try {
    return JSON.parse(load(key) ?? "null") as T | null;
  } catch {
    return null;
  }
}
const stamps = (key = STAMPS): Stamps => loadJSON<Stamps>(key) ?? {};

let before = appearanceValues();
let applying = false;
/** Records when each appearance setting changed here, even with sync off, so turning it on later keeps the newest. */
function track() {
  if (applying) return;
  const after = appearanceValues();
  save(STAMPS, JSON.stringify(stampChanges(before, after, stamps(), Date.now())));
  before = after;
}

const wants = (c: "appearance" | "notifications") => choice.categories.includes(c);

/** syncNow sends this browser's chosen settings and applies what's newer on the server. */
async function syncNow(client: Client): Promise<void> {
  if (!choice.on || !choice.joined) return;
  if (wants("appearance")) await syncAppearance(client);
  if (wants("notifications")) await notifications(client);
  last = Date.now();
  save(LAST, String(last));
  changed();
}

async function syncAppearance(client: Client) {
  const out = await syncCategory(client, "appearance", appearanceValues(), stamps(), "browser");
  applying = true;
  try {
    applyAppearance(out.apply);
  } finally {
    applying = false;
  }
  before = appearanceValues();
  save(STAMPS, JSON.stringify(out.stamps));
}

async function notifications(client: Client) {
  const out = await syncNotifications(
    client,
    { stamps: stamps(NOTIFY_STAMPS), seen: loadJSON<Values>(NOTIFY_SEEN) ?? undefined },
    "browser",
    Date.now(),
  );
  save(NOTIFY_SEEN, JSON.stringify(out.seen));
  save(NOTIFY_STAMPS, JSON.stringify(out.stamps));
}

/**
 * turnOn turns sync on. When the server already holds settings that differ from this browser's it answers true,
 * and nothing syncs until join gets the answer; otherwise it joins at once.
 */
export async function turnOn(client: Client): Promise<boolean> {
  setSyncChoice({ ...choice, on: true, joined: false });
  for (const [category, local] of await localValues(client)) {
    if (differsFrom(local, await fetchSynced(client, category))) return true;
  }
  await join(client, "theirs");
  return false;
}

/** join answers the first-time question: use the settings from the other devices, or this browser's. */
export async function join(client: Client, mode: JoinMode): Promise<void> {
  const now = Date.now();
  for (const [category, local] of await localValues(client)) {
    const key = category === "appearance" ? STAMPS : NOTIFY_STAMPS;
    save(key, JSON.stringify(joinStamps(mode, local, await fetchSynced(client, category), stamps(key), now)));
    if (category === "notifications") save(NOTIFY_SEEN, JSON.stringify(local));
  }
  setSyncChoice({ ...choice, on: true, joined: true });
  await syncNow(client);
}

async function localValues(client: Client): Promise<["appearance" | "notifications", Values][]> {
  const out: ["appearance" | "notifications", Values][] = [];
  if (wants("appearance")) out.push(["appearance", appearanceValues()]);
  if (wants("notifications")) out.push(["notifications", notificationValues(await client.call("notification-settings"))]);
  return out;
}

/** startSettingsSync follows changes and syncs on start, after a change and when the tab comes back. */
export function startSettingsSync(client: Client): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => void syncNow(client).catch(() => undefined), 1500);
  };
  const offLook = onLookChange(() => {
    track();
    soon();
  });
  const offSize = textSizePref.subscribe(() => {
    track();
    soon();
  });
  const onFocus = () => void syncNow(client).catch(() => undefined);
  window.addEventListener("focus", onFocus);
  void syncNow(client).catch(() => undefined);
  return () => {
    clearTimeout(timer);
    offLook();
    offSize();
    window.removeEventListener("focus", onFocus);
  };
}

export function setSyncChoice(next: SyncChoice) {
  choice = next;
  save(CHOICE, JSON.stringify(next));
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
