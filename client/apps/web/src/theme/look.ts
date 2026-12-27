import { useSyncExternalStore } from "react";
// The package's index would bring every colour table into the first load.
import { modeOf, readLook, THEME_ATTRS, type Look } from "@cadenza/tokens/look";
import { followSetting } from "../app/otherTabs.ts";
import { loadStyleFonts } from "./styleFonts.ts";

const KEY = "cadenza.look";
const DARK = "(prefers-color-scheme: dark)";

function saved(): string | null {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null; // storage blocked (private mode): the defaults it is
  }
}

let current: Look = readLook(saved());
const listeners = new Set<() => void>();

function prefersDark(): boolean {
  return typeof matchMedia === "function" && matchMedia(DARK).matches;
}

/** Puts the look on <html> (scheme, light or dark, font pair); the token stylesheet does the rest. */
export function applyLook(look: Look = current, root: HTMLElement = document.documentElement): void {
  const mode = modeOf(look, prefersDark());
  root.setAttribute(THEME_ATTRS.scheme, look.scheme);
  root.setAttribute(THEME_ATTRS.mode, mode);
  root.setAttribute(THEME_ATTRS.font, look.font);
  root.setAttribute(THEME_ATTRS.style, look.style);
  void loadStyleFonts(look.style);
  const bg = getComputedStyle(root).getPropertyValue("--bg").trim();
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", bg);
}

/** Changes the look, saves it on this device and applies it at once. */
export function setLook(patch: Partial<Look>): void {
  current = { ...current, ...patch };
  try {
    localStorage.setItem(KEY, JSON.stringify(current));
  } catch {
    // Not saved (storage blocked); it still applies until the page reloads.
  }
  showLook();
}

function showLook() {
  applyLook(current);
  for (const f of listeners) f();
}

followSetting(KEY, () => {
  current = readLook(saved());
  showLook();
});

/** Starts following the device's light or dark setting while Appearance is Auto. */
export function watchSystemLook(): () => void {
  if (typeof matchMedia !== "function") return () => {};
  const mq = matchMedia(DARK);
  const on = () => current.appearance === "auto" && applyLook(current);
  mq.addEventListener("change", on);
  return () => mq.removeEventListener("change", on);
}

function subscribe(f: () => void) {
  listeners.add(f);
  return () => listeners.delete(f);
}

/** Calls f whenever the look changes (settings sync watches it). */
export function onLookChange(f: () => void): () => void {
  return subscribe(f);
}

/** The current look, outside React. */
export function currentLook(): Look {
  return current;
}

/** The current look; re-renders when it changes. */
export function useLook(): Look {
  return useSyncExternalStore(subscribe, () => current);
}
