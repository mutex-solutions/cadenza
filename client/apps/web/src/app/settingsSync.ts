/**
 * Settings sync for this browser: when it's on, this browser's appearance
 * (style, scheme, font, light or dark, text size) is kept on its server with
 * the newest value of each setting winning, so every browser and phone that
 * syncs looks the same. Sign-ins never sync. The choice and the stamps stay
 * on this browser.
 */
import { useSyncExternalStore } from "react";
import type { Client } from "@cadenza/app-transport";
import { parseSyncChoice, stampChanges, syncCategory, type Stamps, type SyncChoice, type Values } from "@cadenza/app-state";
import type { Look } from "@cadenza/tokens";
import { currentLook, onLookChange, setLook } from "../theme/look.ts";
import { applyTextSize, textSizePref } from "./prefs.ts";

const CHOICE = "cadenza.settings-sync";
const STAMPS = "cadenza.settings-sync.appearance";
const LAST = "cadenza.settings-sync.last";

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

/** This browser's appearance as synced values. */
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

function stamps(): Stamps {
  try {
    return JSON.parse(load(STAMPS) ?? "{}") as Stamps;
  } catch {
    return {};
  }
}

let before = appearanceValues();
let applying = false;
/** Records when each appearance setting changed here, even with sync off, so turning it on later keeps the newest. */
function track() {
  if (applying) return;
  const after = appearanceValues();
  save(STAMPS, JSON.stringify(stampChanges(before, after, stamps(), Date.now())));
  before = after;
}

/** syncNow sends this browser's appearance and applies what's newer on the server. */
export async function syncNow(client: Client): Promise<void> {
  if (!choice.on || !choice.categories.includes("appearance")) return;
  const out = await syncCategory(client, "appearance", appearanceValues(), stamps(), "browser");
  applying = true;
  try {
    applyAppearance(out.apply);
  } finally {
    applying = false;
  }
  before = appearanceValues();
  save(STAMPS, JSON.stringify(out.stamps));
  last = Date.now();
  save(LAST, String(last));
  changed();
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

/** setSyncChoice turns sync on or off for this browser. */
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
