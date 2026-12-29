// A file the app loads later can fail for two reasons, and the app's own page tells them apart. When that page can't be
// had, the server is away: wait for it, then ask for the file again. When it names another build, a deploy removed the
// file: only a reload helps. The sync engine can't tell, as it asks the API, which may be on another host.

const KEY = "cadenza.reloadedForChunk";
const SETTLED_MS = 10_000;
const FIRST_WAIT_MS = 1_000;
const MAX_WAIT_MS = 15_000;
const ANSWER_WITHIN_MS = 10_000;
/**
 * How long a file somebody waits for may take before the server is asked, and how long nothing may come from the server
 * before it counts as away.
 */
const SLOW_MS = 2_000;

/** What each engine, and Vite for a stylesheet, says of a file it couldn't get. Anything else is the file's own error. */
const NOT_LOADED =
  /dynamically imported module|Importing a module script failed|JavaScript MIME type|Cross-origin script load denied|Unable to preload CSS/;

/** Why something the person opened isn't there: the server is away, another page answers for it, or only a reload by hand gets it. */
type Trouble = "away" | "elsewhere" | "reload" | null;

/** The server has this page's build: at once, or after a wait. Or it has another, and the file is gone. */
type Answer = "here" | "back" | "old";

/** A part that loads by itself: nothing is said of it, and nothing reloads for it, until somebody asks for it. */
export interface Part {
  ask: () => void;
  asked: Promise<void>;
}

export function byItself(): Part {
  let ask = () => {};
  const asked = new Promise<void>((r) => (ask = r));
  return { ask, asked };
}

/** What was last heard of the server, for whatever waits for it. */
let server: "away" | "elsewhere" | null = null;
/** How many files wait that somebody pressed or opened something for. */
let wanted = 0;
let reloads = false;
/** The errors of parts that load by themselves. */
const quiet = new WeakSet<Error>();
const listeners = new Set<() => void>();
/** Something was typed or a file picked since the page loaded. Not all of it is kept, so then only the person reloads. */
let typed = false;
let failed = false;
let loading = 0;
let old = false;
let answer: Promise<Answer> | undefined;
let leaving: Promise<void> | undefined;

export const getTrouble = (): Trouble => (reloads ? "reload" : wanted ? server : null);

/** The same for a part that says itself, in its own place, that it waits. */
export const getServer = (): typeof server => server;

export function onTrouble(f: () => void): () => void {
  listeners.add(f);
  return () => listeners.delete(f);
}

function changed(): void {
  for (const f of listeners) f();
}

function heard(now: typeof server): void {
  if (server === now) return;
  server = now;
  changed();
}

/** True for the one reload a tab gets until a page has loaded everything. */
function mayReload(): boolean {
  try {
    if (sessionStorage.getItem(KEY) === "1") return false;
    sessionStorage.setItem(KEY, "1");
    return true;
  } catch {
    return false;
  }
}

/** Leaves the reload to the person, also after the next outage. Never resolves. */
export function needsReload(): Promise<never> {
  reloads = true;
  changed();
  return new Promise(() => {});
}

/** Reloads the page, or leaves that to a person who typed something. */
export function reloadUnlessTyped(): void {
  if (typed) void needsReload();
  else location.reload();
}

/** For a file picked for upload: such a field isn't on the page, so its input event isn't seen here. */
export function keepPage(): void {
  typed = true;
}

/** Reloads the page, or leaves that to a person who typed. Resolves only when a reload didn't help before. */
async function startOver(): Promise<void> {
  if (typed) return needsReload();
  if (!mayReload()) return;
  location.reload();
  return new Promise(() => {});
}

/** Starts over once for all files. */
const leave = (): Promise<void> => (leaving ??= startOver());

/** The entry script a page runs, when it is Cadenza's: only that one also asks for /config.js. */
function entryOf(page: Document): string | null {
  const entry = page.querySelector('script[type="module"][src]');
  return page.querySelector('script[src="/config.js"]') && entry && entry.getAttribute("src");
}

/** True for something this address sent: not a file of another one, and not one that failed. */
const arrived = (e: PerformanceEntry): boolean =>
  e.name.startsWith(`${location.origin}/`) && (e as PerformanceResourceTiming).responseStart > 0;

/**
 * Calls `say` once nothing has come from this address for a while: no answer, and no other file. WebKit can leave the
 * question waiting behind files that wait. Behind files that only load slowly it waits as well, but those keep arriving.
 */
function onSilence(say: () => void): () => void {
  let timer = setTimeout(say, SLOW_MS);
  const arrivals = new PerformanceObserver((list) => {
    if (!list.getEntries().some(arrived)) return;
    clearTimeout(timer);
    timer = setTimeout(say, SLOW_MS);
  });
  arrivals.observe({ entryTypes: ["resource"] });
  return () => {
    clearTimeout(timer);
    arrivals.disconnect();
  };
}

/** The entry script the server has now; "" when another page answers in its place, null when it is away. */
async function askForEntry(): Promise<string | null> {
  const stop = onSilence(() => heard("away"));
  try {
    // Cadenza never redirects "/": a proxy that does wants something of the person, such as a new sign-in.
    const res = await fetch("/", { cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(ANSWER_WITHIN_MS) });
    // Traefik answers 404 while the server restarts.
    if (res.status >= 500 || res.status === 404) return null;
    return entryOf(new DOMParser().parseFromString(await res.text(), "text/html")) ?? "";
  } catch {
    return null;
  } finally {
    stop();
  }
}

let wake: (() => void) | undefined;

/** Try again now instead of waiting for the next automatic check. */
export function retryChunks(): void {
  wake?.();
}

async function untilAnswer(): Promise<Answer> {
  let entry = await askForEntry();
  const waited = !entry;
  for (let ms = FIRST_WAIT_MS; !entry; ms = Math.min(ms * 2, MAX_WAIT_MS)) {
    heard(entry === "" ? "elsewhere" : "away");
    await new Promise<void>((resolve) => {
      const timer = setTimeout(resolve, ms);
      wake = () => {
        clearTimeout(timer);
        resolve();
      };
    });
    wake = undefined;
    entry = await askForEntry();
  }
  heard(null);
  if (entry !== entryOf(document)) return "old";
  return waited ? "back" : "here";
}

/** One question at a time, for every file. */
const askOnce = (): Promise<Answer> => (answer ??= untilAnswer().finally(() => (answer = undefined)));

/** The same for a file that failed. */
function askServer(): Promise<Answer> {
  failed = true;
  return askOnce();
}

/** The same for what somebody wants: the shared message shows as long as it waits. */
async function askAloud(): Promise<Answer> {
  wanted++;
  changed();
  try {
    return await askServer();
  } finally {
    wanted--;
    changed();
  }
}

/**
 * Loads a file that somebody waits for. When the server goes away while many files load, WebKit fails some and leaves
 * the others waiting, without an error. So for a slow one the server is asked too, and the shared message can show.
 */
async function loadAloud<T>(load: () => Promise<T>): Promise<T> {
  let slow = false;
  const timer = setInterval(() => {
    if (!slow) {
      slow = true;
      wanted++;
      changed();
    }
    void askOnce();
  }, SLOW_MS);
  try {
    return await withLaterCalls(load);
  } finally {
    clearInterval(timer);
    if (slow) {
      wanted--;
      changed();
    }
  }
}

/**
 * WebKit keeps the web page a proxy gave in a script's place, for the next import and over a reload. Asking for the
 * scripts again replaces those copies with the server's files.
 */
async function askAgain(e: Error): Promise<void> {
  const early = Array.from(document.querySelectorAll<HTMLLinkElement>('link[rel="modulepreload"]'), (l) => l.href);
  const named = e.message.match(/https?:[^\s'"]+/g) ?? [];
  await Promise.all([...early, ...named].map(refreshScript));
}

// Several imports can fail together. Share one complete download, not just the response headers.
const refreshing = new Map<string, Promise<void>>();
function refreshScript(file: string): Promise<void> {
  const pending = refreshing.get(file);
  if (pending) return pending;
  const read = readScript(file).finally(() => refreshing.delete(file));
  refreshing.set(file, read);
  return read;
}

async function readScript(file: string): Promise<void> {
  const get = (cache: RequestCache) => fetch(file, { cache, signal: AbortSignal.timeout(ANSWER_WITHIN_MS) });
  try {
    const kept = await get("force-cache");
    const script = kept.headers.get("content-type")?.startsWith("text/html") ? await get("reload") : kept;
    await script.arrayBuffer();
  } catch {
    // The import that follows says what is wrong.
  }
}

const notLoaded = (e: unknown): e is Error => e instanceof Error && NOT_LOADED.test(e.message);

/**
 * A later file, and beside it the addresses of the calls that only later files make: they are there before its code runs.
 * After the first time that costs nothing.
 */
export async function withLaterCalls<T>(load: () => Promise<T>): Promise<T> {
  const [file] = await Promise.all([load(), import("./laterCalls.ts").then((m) => m.addLaterCalls())]);
  return file;
}

/**
 * Loads a file, again when the server is back if it was away. Rejects with the file's own error, or when nothing helped.
 * With `part`, for one that loads by itself, it waits without a word.
 */
export async function untilLoaded<T>(load: () => Promise<T>, part?: Part): Promise<T> {
  loading++;
  try {
    for (let tries = 0; ; tries++) {
      try {
        return await (part ? withLaterCalls(load) : loadAloud(load));
      } catch (e) {
        if (!notLoaded(e)) throw e;
        if (part) quiet.add(e);
        const said = await (part ? askServer() : askAloud());
        if (said === "here" && tries === 1) await askAgain(e);
        // Gone, or the server has it and asking again didn't help: only a new page can load it.
        else if (said === "old" || (said === "here" && tries)) {
          await part?.asked;
          await leave();
          throw e;
        }
      }
    }
  } finally {
    loading--;
    settle();
  }
}

/** The same for a part nobody asks for by name, such as work in the background. */
export const quietly = <T>(load: () => Promise<T>): Promise<T> => untilLoaded(load, byItself());

/** Once a page has loaded everything, a later deploy can reload again. */
function settle(): void {
  if (!old || loading || failed) return;
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // Storage blocked: there is no reload to allow again.
  }
}

export function watchStaleChunks(): void {
  window.addEventListener("vite:preloadError", (e) => {
    const error = e.payload;
    if (!notLoaded(error)) return;
    // After whoever loads it has had the error too, and said whether it loads by itself.
    setTimeout(async () => {
      if (!quiet.has(error) && (await askServer()) === "old") await leave();
    });
  });
  window.addEventListener("input", keepPage, true);
  window.setTimeout(() => {
    old = true;
    settle();
  }, SETTLED_MS);
}
