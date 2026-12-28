/** Where this browser keeps the tokens of the sources. */
import type { TokenShelf } from "@cadenza/app-state/web";

/** Browser storage, or memory when the browser blocks it (the sources last until a reload). */
export function browserShelf(key: "localStorage" | "sessionStorage"): TokenShelf {
  try {
    const ls = globalThis[key];
    ls.getItem("cadenza.sources");
    return ls;
  } catch {
    const m = new Map<string, string>();
    return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
  }
}
