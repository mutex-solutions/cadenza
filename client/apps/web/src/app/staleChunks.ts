// A file the app loads later can fail for two reasons, and the app's own page tells them apart. When that page can't be
// had, the server is away: wait for it, then ask for the file again. When it names another build, a deploy removed the
// file: only a reload helps. The sync engine can't tell, as it asks the API, which may be on another host.
import { loadBehind } from "./firstScreen.ts";
import { passOver } from "./loadAgain.ts";
import { notLoaded } from "./notLoaded.ts";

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
/** How long no file may arrive before one that is on its way counts as hanging, though the server answers. */
const HANGS_MS = 60_000;

/** Why something the person opened isn't there: the server is away, another page answers for it, or only a reload by hand gets it. */
type Trouble = "away" | "elsewhere" | "reload" | null;

/** The server has this page's build: at once, or after a wait. Or it has another, and the file is gone. */
type Answer = "here" | "back" | "old";

/**
 * A part that loads by itself: nothing is said of it, and nothing reloads for it, until somebody asks for it. shared:
 * the shared message then says that it waits; any other part says so in its own place.
 */
export interface Part {
  ask: () => void;
  asked: Promise<void>;
  shared: boolean;
  /** Its button is on the first screen already: it doesn't wait for its turn. */
  shown: boolean;
}

export function byItself(shared = false, shown = false): Part {
  let ask = () => {};
  const asked = new Promise<void>((r) => (ask = r));
  return { ask, asked, shared, shown };
}

/** A file that neither came nor failed. */
class Hangs extends Error {}
/** Gives up waiting for each file that is on its way, so that it is asked for again. */
const underWay = new Set<() => void>();

/** What was last heard of the server, for whatever waits for it. */
let server: "away" | "elsewhere" | null = null;
/** How many files wait that somebody pressed or opened something for. */
let wanted = 0;
/** How many screens have their files, but no answer of the server to show. */
let screens = 0;
let reloads = false;
/** Errors already handled by a loader, including imports that fail after their screen was left. */
const handled = new WeakSet<Error>();
const listeners = new Set<() => void>();
/** Something was typed or a file picked since the page loaded. Not all of it is kept, so then only the person reloads. */
let typed = false;
let failed = false;
let loading = 0;
let old = false;
let question: { controller: AbortController; answer: Promise<Answer>; users: number } | undefined;
let leaving: Promise<void> | undefined;

export const getTrouble = (): Trouble => (reloads ? "reload" : ((wanted || screens) && server) || (screens ? "away" : null));

/** The same for a part that says itself, in its own place, that it waits. */
export const getServer = (): typeof server => server;

export function onTrouble(f: () => void): () => void {
  listeners.add(f);
  return () => listeners.delete(f);
}

function changed(): void {
  for (const f of listeners) f();
}

/** Shows the shared message for a screen that can't show without the server and asks again by itself. Returns how to stop. */
export function screenWaits(): () => void {
  screens++;
  changed();
  return () => {
    screens--;
    changed();
  };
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

/** The entry script this page runs. */
const entryHere = () => document.querySelector('script[type="module"][src]')?.getAttribute("src");

/** The same of a page as text, when it is Cadenza's: only that one also asks for /config.js. No page is made of it. */
const entryIn = (html: string): string =>
  (html.includes('<script src="/config.js"') && /<script type="module"[^>]* src="([^"]+)"/.exec(html)?.[1]) || "";

/** True for something this address sent from that folder: not a file of another one, and not one that failed. */
const arrived = (e: PerformanceEntry, folder: string): boolean =>
  e.name.startsWith(location.origin + folder) && (e as PerformanceResourceTiming).responseStart > 0;

/**
 * Calls `say` once nothing has come from this address for a while: no answer, and no other file. WebKit can leave the
 * question waiting behind files that wait. Behind files that only load slowly it waits as well, but those keep arriving.
 */
function onSilence(say: () => void, ms = SLOW_MS, folder = "/"): () => void {
  let timer = setTimeout(say, ms);
  const arrivals = new PerformanceObserver((list) => {
    if (!list.getEntries().some((e) => arrived(e, folder))) return;
    clearTimeout(timer);
    timer = setTimeout(say, ms);
  });
  arrivals.observe({ entryTypes: ["resource"] });
  return () => {
    clearTimeout(timer);
    arrivals.disconnect();
  };
}

/** The entry script the server has now; "" when another page answers in its place, null when it is away. */
async function askForEntry(signal: AbortSignal): Promise<string | null> {
  const stop = onSilence(() => heard("away"));
  const request = new AbortController();
  const cancel = () => {
    stop();
    request.abort();
  };
  signal.addEventListener("abort", cancel);
  const timeout = setTimeout(cancel, ANSWER_WITHIN_MS);
  try {
    // Cadenza never redirects "/": a proxy that does wants something of the person, such as a new sign-in.
    const res = await fetch("/", { cache: "no-store", redirect: "manual", signal: request.signal });
    // Traefik answers 404 while the server restarts.
    if (res.status >= 500 || res.status === 404) return null;
    return entryIn(await res.text());
  } catch {
    return null;
  } finally {
    signal.removeEventListener("abort", cancel);
    clearTimeout(timeout);
    stop();
  }
}

let wake: (() => void) | undefined;

/** Try again now instead of waiting for the next automatic check. */
export function retryChunks(): void {
  wake?.();
}

async function untilAnswer(signal: AbortSignal): Promise<Answer> {
  let entry = await askForEntry(signal);
  // A silence notice alone does not mean the request failed.
  const waited = !entry;
  for (let ms = FIRST_WAIT_MS; !entry && !signal.aborted; ms = Math.min(ms * 2, MAX_WAIT_MS)) {
    heard(entry === "" ? "elsewhere" : "away");
    await new Promise<void>((resolve) => {
      const timer = setTimeout(resolve, ms);
      wake = () => {
        clearTimeout(timer);
        resolve();
      };
    });
    if (signal.aborted) break;
    wake = undefined;
    entry = await askForEntry(signal);
  }
  if (signal.aborted) return "here";
  heard(null);
  if (entry !== entryHere()) return "old";
  if (!waited) return "here";
  for (const giveUp of [...underWay]) giveUp();
  return "back";
}

/** One question at a time. The last file to leave stops both an open request and a wait between requests. */
async function askOnce(signal?: AbortSignal): Promise<Answer> {
  if (!question) {
    const controller = new AbortController();
    const answer = untilAnswer(controller.signal).finally(() => {
      if (question?.controller === controller) question = undefined;
    });
    question = { controller, answer, users: 0 };
  }
  const current = question;
  current.users++;
  const release = () => {
    if (--current.users || current !== question) return;
    question = undefined;
    current.controller.abort();
    wake?.();
    wake = undefined;
    heard(null);
  };
  signal?.addEventListener("abort", release, { once: true });
  try {
    return await current.answer;
  } finally {
    signal?.removeEventListener("abort", release);
    if (!signal?.aborted) release();
  }
}

/** Shows the shared message while the server is away: at once, or for a part once somebody asks for it. Returns how to stop. */
function want(part?: Part): () => void {
  let held = false;
  let over = false;
  const hold = () => {
    if (over) return;
    held = true;
    wanted++;
    changed();
  };
  if (!part) hold();
  else if (part.shared) void part.asked.then(hold);
  return () => {
    over = true;
    if (!held) return;
    held = false;
    wanted--;
    changed();
  };
}

/** A slow file can come while the question about it is still waiting. */
async function orHangs<T>(file: Promise<T>, retry: boolean, signal: AbortSignal, part?: Part): Promise<T> {
  let giveUp = () => {};
  const hangs = new Promise<never>((_, reject) => (giveUp = () => reject(new Hangs())));
  if (!retry) underWay.add(giveUp);
  const stopListening = onSilence(giveUp, retry ? ANSWER_WITHIN_MS : HANGS_MS, "/assets/");
  const checks = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  let unwant: (() => void) | undefined;
  const askLater = () => {
    if (checks.signal.aborted) return;
    timer = setTimeout(async () => {
      unwant ??= want(part);
      if ((await askOnce(checks.signal)) === "old") giveUp();
      else askLater();
    }, SLOW_MS);
  };
  if (part) void part.asked.then(askLater);
  else askLater();
  signal.addEventListener("abort", giveUp);
  try {
    return await Promise.race([file, hangs]);
  } finally {
    signal.removeEventListener("abort", giveUp);
    checks.abort();
    clearTimeout(timer);
    stopListening();
    underWay.delete(giveUp);
    unwant?.();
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
 * One that hangs is asked for again too. With `part`, for one that loads by itself, it waits without a word.
 */
export async function untilLoaded<T>(load: () => Promise<T>, part?: Part, left?: AbortSignal): Promise<T> {
  left?.throwIfAborted();
  loading++;
  const checks = new AbortController();
  const { signal } = checks;
  let arrive!: (value: T) => void;
  const late = new Promise<T>((resolve) => (arrive = resolve));
  const cancel = () => checks.abort();
  left?.addEventListener("abort", cancel);
  try {
    return await Promise.race([late, attempt()]);
  } finally {
    left?.removeEventListener("abort", cancel);
    cancel();
    loading--;
    settle();
  }

  async function attempt(): Promise<T> {
    let retried = false;
    for (let tries = 0; ; tries++) {
      signal.throwIfAborted();
      const file = !part || part.shown ? withLaterCalls(load) : loadBehind(() => withLaterCalls(load), part.asked);
      void file.catch((e: unknown) => {
        if (notLoaded(e)) handled.add(e);
      });
      try {
        return await orHangs(file, retried, signal, part);
      } catch (e) {
        const hangs = e instanceof Hangs;
        if (!hangs && !notLoaded(e)) throw e;
        signal.throwIfAborted();
        if (hangs) {
          // A late success still wins during a probe, the retry, or the wait for somebody to ask.
          void file.then(arrive, () => {});
          passOver();
        }
        failed = true;
        const stop = want(part);
        signal.addEventListener("abort", stop);
        const said = await askOnce(signal).finally(() => {
          signal.removeEventListener("abort", stop);
          stop();
        });
        signal.throwIfAborted();
        if (said === "here" && tries === 1 && !hangs && !retried) await askAgain(e);
        else if (said === "old" || retried || (!hangs && said === "here" && tries)) {
          await part?.asked;
          signal.throwIfAborted();
          await leave();
          throw e;
        }
        if (hangs) retried = true;
      }
    }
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
      if (handled.has(error)) return;
      failed = true;
      if ((await askOnce()) === "old") await leave();
    });
  });
  window.addEventListener("input", keepPage, true);
  window.setTimeout(() => {
    old = true;
    settle();
  }, SETTLED_MS);
}
