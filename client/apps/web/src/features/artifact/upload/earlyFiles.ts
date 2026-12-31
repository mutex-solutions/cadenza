// Files dropped on the page before the app listens for them: public/start.js keeps them, one list for each drop.

declare global {
  interface Window {
    cadenzaDropped?: { files: File[][]; folder?: boolean; start?: () => void; stop: () => void };
  }
}

/** From now on the page's own listeners take what is dropped. */
export const stopEarlyDrops = (): void => window.cadenzaDropped?.stop();

/**
 * They are gone, and the next screen's are still to come: what is dropped meanwhile is kept again. Not by a page whose
 * start.js is an older server's, as while a server is updated: that one can't listen again.
 */
export const startEarlyDrops = (): void => window.cadenzaDropped?.start?.();

/** What was dropped so far, once. */
export function takeEarlyDrops(): File[][] {
  stopEarlyDrops();
  return window.cadenzaDropped?.files.splice(0) ?? [];
}

/** Whether a folder was dropped so far, once. It isn't among the files. */
export function tookFolder(): boolean {
  const early = window.cadenzaDropped;
  const folder = !!early?.folder;
  if (early) early.folder = false;
  return folder;
}

/** How many files were lost as this tab left a page. Only the number is kept, nothing of the files. */
const LOST = "cadenza.filesLost";

/** Files that still wait as the page is left, for the company's sign-in or a reload, can't come along: the next page says so. */
export function countLostDrops(): () => void {
  const leave = () => {
    const n = window.cadenzaDropped?.files.flat().length;
    try {
      if (n) sessionStorage.setItem(LOST, `${n}`);
    } catch {
      // Storage is blocked: the next page can't know.
    }
  };
  // The browser went back to the page as it was, with its files.
  const back = (e: PageTransitionEvent) => void (e.persisted && lostDrops());
  addEventListener("pagehide", leave);
  addEventListener("pageshow", back);
  return () => {
    removeEventListener("pagehide", leave);
    removeEventListener("pageshow", back);
  };
}

/** How many files the page before this one lost, once. */
export function lostDrops(): number {
  try {
    const n = Number(sessionStorage.getItem(LOST));
    sessionStorage.removeItem(LOST);
    return n;
  } catch {
    return 0;
  }
}
