/** What this browser holds of the settings that sync: their values, when each was chosen, and how a synced one is taken. */
import type { SeenChoices, Stamps, Values } from "@cadenza/app-state";
import { knownLook } from "@cadenza/tokens";
import { currentLook, setLook } from "../theme/look.ts";
import { everythingSeenPref, keepNotesStart, NOTES_STAMPS, notesStartPref } from "./notePrefs.ts";
import { textSizePref } from "./prefs.ts";

/** What a browser syncs; the phone also syncs its list of sources. */
export type Category = "appearance" | "notifications" | "notes";

export const STAMPS = "cadenza.settings-sync.appearance";
export const NOTIFY_STAMPS = "cadenza.settings-sync.notifications";
// Notification choices live on the server and change in Settings → Notifications; what the last sync saw tells
// which of them changed since.
export const NOTIFY_SEEN = "cadenza.settings-sync.notifications.seen";

export function load(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
export function save(key: string, v: string) {
  try {
    localStorage.setItem(key, v);
  } catch {
    // storage blocked: sync holds until the page reloads
  }
}

export function appearanceValues(): Values {
  const l = currentLook();
  return { appearance: l.appearance, scheme: l.scheme, font: l.font, style: l.style, textSize: textSizePref.get() };
}

function applyAppearance(v: Values) {
  const { textSize } = v;
  const look = knownLook(v);
  if (Object.keys(look).length) setLook(look);
  if (textSize === "s" || textSize === "m" || textSize === "l") textSizePref.set(textSize);
}

export function loadJSON<T>(key: string): T | null {
  try {
    return JSON.parse(load(key) ?? "null") as T | null;
  } catch {
    return null;
  }
}
export const stamps = (key = STAMPS): Stamps => loadJSON<Stamps>(key) ?? {};

/** The choices about notes as synced values; the phone uses the same names. */
export const noteValues = (): Values => ({ notes_start: notesStartPref.get(), everything_seen: everythingSeenPref.get() });

function applyNotes(v: Values, next: Stamps) {
  if (v.notes_start === "owner" || v.notes_start === "level") notesStartPref.set(v.notes_start);
  if (typeof v.everything_seen === "boolean") everythingSeenPref.set(v.everything_seen);
  keepNotesStart(next);
}

/** The categories kept in this browser. */
export const HERE = {
  appearance: { key: STAMPS, values: appearanceValues, apply: applyAppearance },
  notes: { key: NOTES_STAMPS, values: noteValues, apply: applyNotes },
};

// Notification choices stay on this browser's own server; only their synced copy is on the other source.
export const keptPrefs = (): SeenChoices => ({ stamps: stamps(NOTIFY_STAMPS), seen: loadJSON<Values>(NOTIFY_SEEN) ?? undefined });

export function keepPrefs(k: SeenChoices) {
  if (k.seen) save(NOTIFY_SEEN, JSON.stringify(k.seen));
  save(NOTIFY_STAMPS, JSON.stringify(k.stamps));
}
