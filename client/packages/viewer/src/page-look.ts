// Remembers, in this browser, how the reader wanted a web page shown: My theme or Original. By the page's file, the
// last hundred; storage that is blocked or full keeps nothing.
import type { PageLookName, PageLookStore } from "./types.ts";

const KEY = "cadenza.pageLook";
const KEEP = 100;

type Kept = [sha256: string, look: PageLookName][];

function read(storage: Pick<Storage, "getItem">): Kept {
  try {
    const list: unknown = JSON.parse(storage.getItem(KEY) ?? "[]");
    if (!Array.isArray(list)) return [];
    return list.filter((e): e is Kept[number] => Array.isArray(e) && typeof e[0] === "string" && (e[1] === "theme" || e[1] === "original"));
  } catch {
    return [];
  }
}

export function keptPageLook(storage: () => Pick<Storage, "getItem" | "setItem">): PageLookStore {
  // For this visit, where nothing can be stored. What is stored is read each time, so a sign-out that clears it counts.
  const now = new Map<string, PageLookName>();
  return {
    get(sha256) {
      try {
        return read(storage()).find((e) => e[0] === sha256)?.[1] ?? now.get(sha256);
      } catch {
        return now.get(sha256);
      }
    },
    set(sha256, look) {
      try {
        const s = storage();
        const list = read(s).filter((e) => e[0] !== sha256);
        list.push([sha256, look]);
        s.setItem(KEY, JSON.stringify(list.slice(-KEEP)));
        now.delete(sha256);
      } catch {
        now.set(sha256, look);
      }
    },
  };
}
