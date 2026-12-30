import { sourceWords, type SourceLibrary } from "@cadenza/app-state";

/** "Can't reach Home." when a source you are signed in to can't be reached: its library, or it is one of `lost`. */
export function cantReach(libs: readonly SourceLibrary[], lost: readonly string[] = []): string | undefined {
  const away = libs.filter((l) => l.signedIn && (!l.reachable || lost.includes(l.source.id)));
  if (!away[0]) return undefined;
  const list = libs.map((l) => l.source);
  return `Can't reach ${away.length === 1 ? sourceWords(list, away[0].source) : "some sources"}.`;
}

export const UP_TO_DATE = "Up to date";

/** What a pull ends with: "Up to date" only when every source answered; nothing when there was none to ask, or when
 * one gave no answer (`missed`) but a search or a live change has asked again since. */
export function pullResult(libs: readonly SourceLibrary[], error: string | null, missed = false): string | null {
  return cantReach(libs) ?? error ?? (libs.some((l) => l.signedIn) && !missed ? UP_TO_DATE : null);
}

/**
 * What the screen says went wrong and in which place: the error line, the line at the foot, or the empty page. The same
 * words in another place are said again, so they count as new.
 */
export function failureSaid(error: string | null, offlineLine: string | undefined, emptyPage: string | undefined): string | undefined {
  if (error) return `error: ${error}`;
  if (offlineLine) return `line: ${offlineLine}`;
  return emptyPage && `page: ${emptyPage}`;
}
