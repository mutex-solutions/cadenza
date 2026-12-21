// After a deploy the previous build's hashed chunks are gone, so a tab opened
// before it fails to load a lazy screen. Reload once to pick up the new build.

const KEY = "cadenza.reloadedForChunk";

/**
 * Handles a failed chunk preload: reloads at most once per tab, then lets the error through.
 * @internal Exported for its tests.
 */
export function onPreloadError(
  event: Event,
  store: Pick<Storage, "getItem" | "setItem"> = sessionStorage,
  reload: () => void = () => location.reload(),
): void {
  let reloaded: boolean;
  try {
    reloaded = store.getItem(KEY) === "1";
    if (!reloaded) store.setItem(KEY, "1");
  } catch {
    reloaded = true;
  }
  if (reloaded) return;
  event.preventDefault();
  reload();
}

/**
 * Clears the guard once the app has loaded, so a later deploy can reload again.
 * @internal Exported for its tests.
 */
export function settleStaleChunks(store: Pick<Storage, "removeItem"> = sessionStorage): void {
  try {
    store.removeItem(KEY);
  } catch {
    // Storage blocked: the guard simply stays.
  }
}

export function watchStaleChunks(): void {
  window.addEventListener("vite:preloadError", (e) => onPreloadError(e));
  window.setTimeout(() => settleStaleChunks(), 10_000);
}
