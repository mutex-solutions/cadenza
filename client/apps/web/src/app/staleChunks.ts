// A lazy screen's file can fail to load for two reasons, and the app's own page tells them apart. When it can't be
// had, the server is down: wait for it, then ask for the file again. When it names another build, a deploy removed
// the file: only a reload helps. The sync engine can't tell, as it asks the API, which may be on another host.

const KEY = "cadenza.reloadedForChunk";
const SETTLED_MS = 10_000;
const FIRST_WAIT_MS = 1_000;
const MAX_WAIT_MS = 15_000;
const ANSWER_WITHIN_MS = 10_000;

let failed = false;
/** Something was typed since the first file that is still waited for failed. */
let typed = false;
let waiting = 0;
const listeners = new Set<() => void>();
let answer: Promise<boolean> | undefined;
let leaving: Promise<never> | undefined;

function wait(by: 1 | -1): void {
  waiting += by;
  for (const f of listeners) f();
}

/** Whether a file waits for the server. */
export const isWaiting = (): boolean => waiting > 0;

export function onWaiting(f: () => void): () => void {
  listeners.add(f);
  return () => listeners.delete(f);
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

/** Reloads the page, or leaves that to the person when it would take what they typed. Rejects when a reload didn't help. */
async function startOver(): Promise<never> {
  if (!typed) {
    if (!mayReload()) throw new Error("A file of this page is missing, also after a reload.");
    location.reload();
  }
  return new Promise<never>(() => {});
}

/** The app's page from the server; "" when something else or nothing answers. */
async function askForPage(): Promise<string> {
  try {
    const res = await fetch("/", { cache: "no-store", signal: AbortSignal.timeout(ANSWER_WITHIN_MS) });
    const html = res.ok ? await res.text() : "";
    return html.includes('id="root"') ? html : "";
  } catch {
    return "";
  }
}

/** Resolves once the server answers with this page's build, to whether that took a wait. */
async function untilAnswer(): Promise<boolean> {
  const entry = document.querySelector('script[type="module"][src]')?.getAttribute("src") ?? "";
  let html = await askForPage();
  const waited = !html;
  for (let ms = FIRST_WAIT_MS; !html; ms = Math.min(ms * 2, MAX_WAIT_MS)) {
    await new Promise((r) => setTimeout(r, ms));
    html = await askForPage();
  }
  return html.includes(entry) ? waited : (leaving ??= startOver());
}

/** One question at a time, for every file that failed. */
function serverAnswers(): Promise<boolean> {
  failed = true;
  if (!answer) {
    if (!waiting) typed = false;
    answer = untilAnswer().finally(() => (answer = undefined));
  }
  return answer;
}

/** Loads a file, again when the server is back if it was down. Rejects only when neither that nor a reload helped. */
export async function untilLoaded<T>(load: () => Promise<T>): Promise<T> {
  try {
    return await load();
  } catch {
    // The server's answer says what to do.
  }
  wait(1);
  try {
    for (let again = false; ; again = true) {
      const waited = await serverAnswers();
      // The server has the file, but the browser may remember that it failed: WebKit does for what a script imports.
      if (again && !waited) await (leaving ??= startOver());
      try {
        return await load();
      } catch {
        // Asked again above: the server may have gone once more.
      }
    }
  } finally {
    wait(-1);
  }
}

export function watchStaleChunks(): void {
  window.addEventListener("vite:preloadError", () => void serverAnswers().catch(() => undefined));
  window.addEventListener("input", () => (typed = true), true);
  // Once a page has loaded everything, a later deploy can reload again.
  window.setTimeout(() => {
    try {
      if (!failed) sessionStorage.removeItem(KEY);
    } catch {
      // Storage blocked: there is no reload to allow again.
    }
  }, SETTLED_MS);
}
