/** The note when another server has something for you. It comes with what talks to those servers (registry.ts). */
import type { Toaster } from "@cadenza/ui-web";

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
