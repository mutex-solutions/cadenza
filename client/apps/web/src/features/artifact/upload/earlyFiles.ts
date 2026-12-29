// Files dropped on the page before the app listens for them: public/start.js keeps them, one list for each drop.

declare global {
  interface Window {
    cadenzaDropped?: { files: File[][]; stop: () => void };
  }
}

/** From now on the page's own listeners take what is dropped, or on a page that takes no files, the browser does. */
export const stopEarlyDrops = (): void => window.cadenzaDropped?.stop();

/** What was dropped so far, once. */
export function takeEarlyDrops(): File[][] {
  stopEarlyDrops();
  return window.cadenzaDropped?.files.splice(0) ?? [];
}
