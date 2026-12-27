/** The browser parts of the sources: where their tokens are kept, and the note when one needs you. */
import type { TokenShelf } from "@cadenza/app-state/web";
import type { Toaster } from "@cadenza/ui-web";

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

function needsYouText(name: string, n: number): string {
  return `${n} ${n === 1 ? "needs" : "need"} you on ${name}`;
}

/** notifyNeedsYou shows a toast and, while the tab is in the background, a notification. */
export function notifyNeedsYou(toaster: Toaster, name: string, n: number): void {
  const text = needsYouText(name, n);
  toaster.show(text);
  try {
    if (document.hidden && typeof Notification === "function" && Notification.permission === "granted") {
      // It says more needs you than before, so it rings although the last one may still be there.
      const again = { renotify: true };
      new Notification("Cadenza", { body: text, tag: `cadenza-source-${name}`, ...again });
    }
  } catch {
    /* notifications unavailable */
  }
}
