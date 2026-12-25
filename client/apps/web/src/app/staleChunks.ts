// A file the app loads later can fail for two reasons, and the app's own page tells them apart. When that page can't be
// had, the server is away: wait for it, then ask for the file again. When it names another build, a deploy removed the
// file: only a reload helps. The sync engine can't tell, as it asks the API, which may be on another host.

const KEY = "cadenza.reloadedForChunk";
const SETTLED_MS = 10_000;
const FIRST_WAIT_MS = 1_000;
const MAX_WAIT_MS = 15_000;
const ANSWER_WITHIN_MS = 10_000;

/** What each engine, and Vite for a stylesheet, says of a file it couldn't get. Anything else is the file's own error. */
const NOT_LOADED =
  /dynamically imported module|Importing a module script failed|JavaScript MIME type|Cross-origin script load denied|Unable to preload CSS/;

/** Why something the person opened isn't there: the server is away, another page answers for it, or only a reload by hand gets it. */
type Trouble = "away" | "elsewhere" | "reload" | null;

/** The server has this page's build: at once, or after a wait. Or the file is gone, and a reload didn't help. */
type Answer = "here" | "back" | "gone";

let trouble: Trouble = null;
const listeners = new Set<() => void>();
/** Something was typed or a file picked since the page loaded. Not all of it is kept, so then only the person reloads. */
let typed = false;
let failed = false;
let loading = 0;
let old = false;
let answer: Promise<Answer> | undefined;
let leaving: Promise<Answer> | undefined;

export const getTrouble = (): Trouble => trouble;

export function onTrouble(f: () => void): () => void {
  listeners.add(f);
  return () => listeners.delete(f);
}

/** Says it once. What needs a reload still does after the next outage. */
function tell(now: Trouble): void {
  if (trouble === now || trouble === "reload") return;
  trouble = now;
  for (const f of listeners) f();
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

/** Leaves the reload to the person. Never resolves. */
export function needsReload(): Promise<never> {
  tell("reload");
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
async function startOver(): Promise<Answer> {
  if (typed) return needsReload();
  if (!mayReload()) return "gone";
  location.reload();
  return new Promise(() => {});
}

/** Starts over once for all files. */
const leave = (): Promise<Answer> => (leaving ??= startOver());

/** The entry script a page runs, when it is Cadenza's: only that one also asks for /config.js. */
function entryOf(page: Document): string | null {
  const entry = page.querySelector('script[type="module"][src]');
  return page.querySelector('script[src="/config.js"]') && entry && entry.getAttribute("src");
}

/** The entry script the server has now; "" when another page answers in its place, null when it is away. */
async function askForEntry(): Promise<string | null> {
  try {
    // Cadenza never redirects "/": a proxy that does wants something of the person, such as a new sign-in.
    const res = await fetch("/", { cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(ANSWER_WITHIN_MS) });
    // Traefik answers 404 while the server restarts.
    if (res.status >= 500 || res.status === 404) return null;
    return entryOf(new DOMParser().parseFromString(await res.text(), "text/html")) ?? "";
  } catch {
    return null;
  }
}

async function untilAnswer(): Promise<Answer> {
  let entry = await askForEntry();
  const waited = !entry;
  for (let ms = FIRST_WAIT_MS; !entry; ms = Math.min(ms * 2, MAX_WAIT_MS)) {
    tell(entry === "" ? "elsewhere" : "away");
    await new Promise((r) => setTimeout(r, ms));
    entry = await askForEntry();
  }
  if (waited) tell(null);
  if (entry !== entryOf(document)) return leave();
  return waited ? "back" : "here";
}

/** One question at a time, for every file that failed. */
function askServer(): Promise<Answer> {
  failed = true;
  return (answer ??= untilAnswer().finally(() => (answer = undefined)));
}

/**
 * WebKit keeps the web page a proxy gave in a script's place, for the next import and over a reload. Asking for the
 * scripts again replaces those copies with the server's files.
 */
async function askAgain(e: Error): Promise<void> {
  const early = Array.from(document.querySelectorAll<HTMLLinkElement>('link[rel="modulepreload"]'), (l) => l.href);
  const named = e.message.match(/https?:[^\s'"]+/g) ?? [];
  const get = (file: string, cache: RequestCache) => fetch(file, { cache, signal: AbortSignal.timeout(ANSWER_WITHIN_MS) });
  await Promise.all(
    [...early, ...named].map(async (file) => {
      try {
        const kept = await get(file, "force-cache");
        if ((kept.headers.get("content-type") ?? "").startsWith("text/html")) await get(file, "reload");
      } catch {
        // The import that follows says what is wrong.
      }
    }),
  );
}

const notLoaded = (e: unknown): e is Error => e instanceof Error && NOT_LOADED.test(e.message);

/** Loads a file, again when the server is back if it was away. Rejects with the file's own error, or when nothing helped. */
export async function untilLoaded<T>(load: () => Promise<T>): Promise<T> {
  loading++;
  try {
    for (let tries = 0; ; tries++) {
      try {
        return await load();
      } catch (e) {
        if (!notLoaded(e)) throw e;
        let said = await askServer();
        if (said === "here" && tries === 1) await askAgain(e);
        // The server has the file and asking again didn't help: only a new page can load it.
        else if (said === "here" && tries) said = await leave();
        if (said === "gone") throw e;
      }
    }
  } finally {
    loading--;
    settle();
  }
}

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
    if (notLoaded(e.payload)) void askServer();
  });
  window.addEventListener("input", keepPage, true);
  window.setTimeout(() => {
    old = true;
    settle();
  }, SETTLED_MS);
}
