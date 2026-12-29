// What the build puts in place of every import() of a later file (scripts/load-again.mjs).
import { notLoaded } from "./notLoaded.ts";

type Import = (file: string) => Promise<unknown>;

/** How often each file couldn't be had. */
const failed = new Map<string, number>();

/**
 * Loads a later file. WebKit asks again for a file that is imported by itself, but not for one that another file
 * imports: that stays failed, and so does what imports it. So after a failure, when the file still can't be had, each
 * file it needs is imported by itself, and then the file under another address. The server ignores what follows the "?".
 * other is the address of a file that passes this one on, for one that may run only once.
 * parts are files it needs that Vite doesn't name.
 * @internal Exported for its tests.
 */
export async function loadLater(file: string, load: Import, other = file, parts: string[] = []): Promise<unknown> {
  const before = failed.get(file) ?? 0;
  try {
    return await load(file).catch(async (e: unknown) => {
      if (!before || !notLoaded(e)) throw e;
      // Vite names here all that the later files asked for so far need.
      const needed = document.querySelectorAll<HTMLLinkElement>('link[rel="modulepreload"]');
      const files = [...Array.from(needed, (l) => l.href.replace(/.*\//, "")), ...parts];
      await Promise.allSettled(files.map(load));
      return load(`${other}?again=${before}`);
    });
  } catch (e) {
    if (notLoaded(e)) failed.set(file, before + 1);
    throw e;
  }
}

Object.assign(globalThis, { cadenzaLoad: loadLater });
