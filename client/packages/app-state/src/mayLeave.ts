// Leaving a screen whose words are nowhere else: what is on it is asked first, however the person leaves.

/**
 * Asked before another screen takes the place of this one. Nothing when it may go at once; else whether it may, once
 * that is known.
 */
export type MayLeave = () => Promise<boolean> | undefined;
const asking = new Set<MayLeave>();

/** Asks f before the screen goes. Returns what ends it. */
export function askLeaving(f: MayLeave): () => void {
  asking.add(f);
  return () => void asking.delete(f);
}

/** True when something on the screen holds it; go runs once all of it lets go. The last one opened lies on top: it asks first. */
export function heldBack(go: () => void, passed: readonly MayLeave[] = []): boolean {
  for (const f of [...asking].reverse()) {
    const may = passed.includes(f) ? undefined : f();
    if (!may) continue;
    void may.then((yes) => {
      if (yes && !heldBack(go, [...passed, f])) go();
    });
    return true;
  }
  return false;
}
