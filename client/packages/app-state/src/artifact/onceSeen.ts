/** What an app knows of being in front: a page's visibility, or a phone app's state. */
export interface InFront {
  now: () => boolean;
  /** Calls f after every change; the answer ends that. */
  onChange: (f: () => void) => () => void;
}

/**
 * Runs seen once: now, or when the person comes back to the page or app. For a message on the screen that counts as
 * read; one that came in the background and was closed there was never read. The answer calls it off.
 */
export function onceSeen(inFront: InFront, seen: () => void): () => void {
  if (inFront.now()) {
    seen();
    return () => undefined;
  }
  const stop = inFront.onChange(() => {
    if (!inFront.now()) return;
    stop();
    seen();
  });
  return stop;
}
