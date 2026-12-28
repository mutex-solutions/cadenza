import type { Source, SyncChoice } from "@cadenza/app-state";

/** The address of the source settings sync through while this phone isn't signed in to it: no other is taken for it. */
export function syncPausedFor(
  choice: Pick<SyncChoice, "on" | "through">,
  sources: { conns: Record<string, { signedIn: boolean; source: Source }> },
): string | undefined {
  const there = Object.values(sources.conns).some((c) => c.signedIn && c.source.url === choice.through);
  return choice.on && !there ? choice.through : undefined;
}
