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
/** Asks for the files of the screen that is opened next, before all that waits. */
let next: (() => void) | undefined;
/** The longest wait ended before the first screen had anything to show. */
let late = false;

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
  next?.();
  for (const f of waiting) f();
  waiting.clear();
}

function tooLong(): void {
  late = !drawn;
  done();
}

/**
 * The screen has what it shows first: what waits starts once that is painted and the next frame, for a first tap, is too.
 * `then` starts before all that waits: it asks for the files of the screen that is opened next. When the longest wait
 * ended before this, nothing waits any more, and it starts at once. After a first screen that showed it never starts.
 */
export function firstScreenShows(then?: () => void): void {
  if (shown) {
    if (late) then?.();
    late = false;
    return;
  }
  next = then;
  draw();
  requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(done)));
  setTimeout(done, FRAME_MS);
}

/** The longest what loads by itself waits for others: a file can hang without an error. */
const TURN_MS = 10_000;
/** How many parts load by themselves at once: a browser asks for six files at a time, and a screen opened then waits for those. */
const AT_ONCE = 3;

/** How many loads somebody waits for, and how many run by themselves. */
let ahead = 0;
let behind = 0;
/** Parts that wait for their turn, the first one first. */
const turns = new Set<() => void>();

/** Lets one part start; it calls this again once it is counted. */
function nextTurn(): void {
  const [go] = turns;
  if (!go || ahead || behind >= AT_ONCE) return;
  // Several parts can finish together, before any of the next ones start. Reserve this place now.
  behind++;
  turns.delete(go);
  go();
}

/** Counts a load until it ends, or hangs. */
function counted(loads: Promise<unknown>, count: (by: 1 | -1) => void): void {
  count(1);
  let timer: ReturnType<typeof setTimeout>;
  const over = new Promise<void>((r) => (timer = setTimeout(r, TURN_MS)));
  const ends = () => {
    clearTimeout(timer);
    count(-1);
    nextTurn();
  };
  void Promise.race([loads, over]).then(ends, ends);
}

/** Loads the files of a screen: what loads by itself and hasn't started waits for them. */
export function loadAhead<T>(load: () => Promise<T>): Promise<T> {
  const loads = load();
  counted(loads, (by) => (ahead += by));
  return loads;
}

/** Starts a part that comes by itself, and counts it once the first screen shows. */
function start<T>(load: () => Promise<T>): Promise<T> {
  const loads = load();
  if (shown) counted(loads, (by) => (behind += by));
  nextTurn();
  return loads;
}

/**
 * Loads a part that comes by itself. After the first screen it takes its turn, unless somebody asks for it. One that
 * has nothing to wait for is handed on as it is: whoever loads it hears of it at the same moment as without turns.
 */
export function loadBehind<T>(load: () => Promise<T>, asked: Promise<void>): Promise<T> {
  if (!shown || !(ahead || behind >= AT_ONCE)) return start(load);
  let go = () => {};
  const turn = new Promise<void>((r) => (go = r));
  turns.add(go);
  return Promise.race([turn, asked]).then(() => {
    // Only nextTurn took it out and reserved a place. A press goes straight to start.
    if (!turns.delete(go)) behind--;
    return start(load);
  });
}

function subscribe(f: () => void): () => void {
  waiting.add(f);
  timer ??= setTimeout(tooLong, LONGEST_MS);
  return () => void waiting.delete(f);
}

/** Runs f as the first screen is drawn, without waiting for it to be painted: for files that must be there for a first press. */
export function withFirstScreen(f: () => void): void {
  if (drawn) return f();
  first.add(f);
  timer ??= setTimeout(tooLong, LONGEST_MS);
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
  next = undefined;
  late = false;
  ahead = behind = 0;
  turns.clear();
  waiting.clear();
  first.clear();
}
