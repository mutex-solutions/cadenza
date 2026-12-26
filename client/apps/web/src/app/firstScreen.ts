// What the first screen doesn't need waits until it is on the page: every file and request before that makes it later.
import { useSyncExternalStore } from "react";

/** The longest anything waits, for a screen that can't show because the server is away. */
const LONGEST_MS = 4000;
/** A hidden tab draws no frames. */
const FRAME_MS = 200;

let shown = false;
let timer: ReturnType<typeof setTimeout> | undefined;
const waiting = new Set<() => void>();
/** What somebody may press at once: it is asked for as the first screen is drawn, before all that waits. */
const first = new Set<() => void>();
let drawn = false;

function draw(): void {
  if (drawn) return;
  drawn = true;
  for (const f of first) f();
  first.clear();
}

function done(): void {
  if (shown) return;
  shown = true;
  clearTimeout(timer);
  draw();
  for (const f of waiting) f();
  waiting.clear();
}

/** The screen has what it shows first: what waits starts once that is painted and the next frame, for a first tap, is too. */
export function firstScreenShows(): void {
  if (shown) return;
  draw();
  requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(done)));
  setTimeout(done, FRAME_MS);
}

function subscribe(f: () => void): () => void {
  waiting.add(f);
  timer ??= setTimeout(done, LONGEST_MS);
  return () => void waiting.delete(f);
}

/** Runs f as the first screen is drawn, without waiting for it to be painted: for files that must be there for a first press. */
export function withFirstScreen(f: () => void): void {
  if (drawn) return f();
  first.add(f);
  timer ??= setTimeout(done, LONGEST_MS);
}

/** Runs f once the first screen shows, at once when it does already. Returns what takes it back. */
export function afterFirstScreen(f: () => void): () => void {
  if (!shown) return subscribe(f);
  f();
  return () => undefined;
}

/** Whether the first screen shows; draws again when it does. */
export const useFirstScreen = (): boolean => useSyncExternalStore(subscribe, () => shown);

/** @internal For the tests: as when the page has just opened. */
export function forgetFirstScreen(): void {
  clearTimeout(timer);
  timer = undefined;
  shown = false;
  drawn = false;
  waiting.clear();
  first.clear();
}
