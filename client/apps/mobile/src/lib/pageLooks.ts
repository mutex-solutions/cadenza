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

/** Keeps one choice; a failed write only leaves it unset next time. */
export async function keepPageLook(store: SecureStoreLike, sha256: string, look: PageLook): Promise<void> {
  const list = parse(await store.getItemAsync(STORE_KEYS.pageLook).catch(() => null)).filter((e) => e[0] !== sha256);
  list.push([sha256, look]);
  await store.setItemAsync(STORE_KEYS.pageLook, JSON.stringify(list.slice(-KEEP))).catch(() => undefined);
}
