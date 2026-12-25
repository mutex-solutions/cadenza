import type { SourceLibrary } from "@cadenza/app-state";

/** "Can't reach Home." when a source you are signed in to can't be reached. */
export function cantReach(libs: readonly SourceLibrary[]): string | undefined {
  const away = libs.filter((l) => l.signedIn && !l.reachable);
  if (!away[0]) return undefined;
  return `Can't reach ${away.length === 1 ? away[0].source.name : "some sources"}.`;
}

/** What a pull ends with: "Up to date" only when every source answered; nothing when there was none to ask, or when
 * one gave no answer (`missed`) but a search or a live change has asked again since. */
export function pullResult(libs: readonly SourceLibrary[], error: string | null, missed = false): string | null {
  return cantReach(libs) ?? error ?? (libs.some((l) => l.signedIn) && !missed ? "Up to date" : null);
}
