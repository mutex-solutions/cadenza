// How the reader wanted single web pages shown, My theme or Original, kept on this phone by the page's file: the last
// twenty, small enough for the secure store. Nothing of a page but its file's name is kept.
import type { SecureStoreLike } from "./session";
import { STORE_KEYS } from "./storeKeys";

export type PageLook = "theme" | "original";
export type PageLooks = Record<string, PageLook>;

const KEEP = 20;
const SHA = /^[0-9a-f]{64}$/;

function parse(raw: string | null): [string, PageLook][] {
  try {
    const list: unknown = JSON.parse(raw ?? "[]");
    if (!Array.isArray(list)) return [];
    return list.filter(
      (e): e is [string, PageLook] =>
        Array.isArray(e) && typeof e[0] === "string" && SHA.test(e[0]) && (e[1] === "theme" || e[1] === "original"),
    );
  } catch {
    return [];
  }
}

/** What is kept; nothing when the store can't be read. */
export async function readPageLooks(store: SecureStoreLike): Promise<PageLooks> {
  return Object.fromEntries(parse(await store.getItemAsync(STORE_KEYS.pageLook).catch(() => null)));
}

// One after the other, so two choices made together are both kept and none comes back after it was forgotten.
let last: Promise<unknown> = Promise.resolve();
function inTurn<T>(job: () => Promise<T>): Promise<T> {
  const next = last.then(job, job);
  last = next.catch(() => undefined);
  return next;
}

/** Keeps one choice. A list that can't be read is left as it is; a failed write only leaves the choice unset. */
export function keepPageLook(store: SecureStoreLike, sha256: string, look: PageLook): Promise<void> {
  return inTurn(async () => {
    let raw: string | null;
    try {
      raw = await store.getItemAsync(STORE_KEYS.pageLook);
    } catch {
      return;
    }
    const list = parse(raw).filter((e) => e[0] !== sha256);
    list.push([sha256, look]);
    await store.setItemAsync(STORE_KEYS.pageLook, JSON.stringify(list.slice(-KEEP))).catch(() => undefined);
  });
}

/** Forgets every choice, after any that is being kept right now. */
export function forgetPageLooks(store: SecureStoreLike): Promise<void> {
  return inTurn(() => store.deleteItemAsync(STORE_KEYS.pageLook));
}
