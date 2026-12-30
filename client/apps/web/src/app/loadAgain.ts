// What the build puts in place of every import() of a later file (scripts/load-again.mjs).
import { onKeysPage } from "./keysPage.ts";
import { notLoaded } from "./notLoaded.ts";

/** After this a file isn't just slow to start; and as long may the files that another one needs take when some hang. */
const WHILE_MS = 2_000;

type Import = (file: string) => Promise<unknown>;

/** How often each file couldn't be had. */
const failed = new Map<string, number>();
/** Share a download also on WebKit, where each control can otherwise start a separate retry. */
const asked = new Map<string, { since: number; result: Promise<unknown> }>();
/** The files that never came: asking for them under the same address would wait with the first request. */
const hung = new Map<string, Promise<unknown>>();

/** From now on the files that have been on their way for a while are asked for under another address. */
export function passOver(): void {
  for (const [file, { since, result }] of asked) {
    if (hung.has(file) || performance.now() - since < WHILE_MS) continue;
    asked.delete(file);
    // The original can still succeed, even for a screen that joined during the retry.
    hung.set(
      file,
      result.catch(() => new Promise<never>(() => {})),
    );
    failed.set(file, (failed.get(file) ?? 0) + 1);
  }
}

/**
 * Loads a later file. WebKit asks again for a file that is imported by itself, but not for one that another file
 * imports: that stays failed, and so does what imports it. So after a failure, when the file still can't be had, each
 * file it needs is imported by itself, and then the file under another address. The server ignores what follows the "?".
 * other is the address of a file that passes this one on, for one that may run only once.
 * The page for keys has no hash for another address, so there only a reload helps.
 * parts are files it needs that Vite doesn't name.
 * @internal Exported for its tests.
 */
export function loadLater(file: string, load: Import, other = file, parts: string[] = []): Promise<unknown> {
  const pending = asked.get(file);
  if (pending) return pending.result;
  const next = download(file, load, other, parts);
  const original = hung.get(file);
  const result = original ? Promise.race([original, next]) : next;
  const forget = () => {
    if (asked.get(file)?.result === result) asked.delete(file);
  };
  // Normally the browser keeps the module. With two addresses keep the one that came first.
  void result.then(() => {
    if (!original) forget();
  }, forget);
  asked.set(file, { since: performance.now(), result });
  return result;
}

async function download(file: string, load: Import, other: string, parts: string[]): Promise<unknown> {
  const before = failed.get(file) ?? 0;
  try {
    if (!hung.has(file) || onKeysPage()) {
      try {
        return await load(file);
      } catch (e) {
        if (!before || !notLoaded(e) || onKeysPage()) throw e;
      }
    }
    // Vite names here all that the later files asked for so far need.
    const needed = document.querySelectorAll<HTMLLinkElement>('link[rel="modulepreload"]');
    const files = [...Array.from(needed, (l) => l.href.replace(/.*\//, "")), ...parts];
    const all = Promise.allSettled(files.map(load));
    // A dependency can be waiting on the same stalled request.
    if (hung.size) await Promise.race([all, new Promise((resolve) => setTimeout(resolve, WHILE_MS))]);
    else await all;
    return await load(`${other}?again=${before}`);
  } catch (e) {
    if (notLoaded(e) && (failed.get(file) ?? 0) === before) failed.set(file, before + 1);
    throw e;
  }
}

Object.assign(globalThis, { cadenzaLoad: loadLater });
