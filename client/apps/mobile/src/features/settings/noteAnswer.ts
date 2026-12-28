// What becomes of a new note that doesn't start as Only you: it follows the level of the source it goes to.
import { S } from "@cadenza/strings";
import type { Source } from "@cadenza/app-state";
import { ASK_AGAIN, placeOfSource, placesOf } from "../../lib/newPlace";

const W = S.phoneSettings;

/** At the level Everything agents read a note; below it they see its title. */
export const audience = (level: number | undefined): string | undefined =>
  level === undefined ? undefined : level >= 4 ? W.readThem : W.seeTitles;

/**
 * The one answer for all new notes, or "Varies by server". The source chosen for new notes answers. While it is signed out,
 * none is signed in, or one hasn't said its level, no other source's answer stands in its place.
 */
export function agentsAnswer(
  sources: { list: Source[] | undefined; conns: Record<string, { signedIn: boolean }> },
  saved: string,
  levelOf: (id: string) => number | undefined,
): string {
  const open = placesOf(sources);
  const chosen = saved && saved !== ASK_AGAIN ? (sources.list ?? []).find((s) => placeOfSource(s.id) === saved) : undefined;
  const asked = chosen ? open.filter((s) => s === chosen) : open;
  const answers = new Set(asked.map((s) => audience(levelOf(s.id))));
  const [only] = answers;
  return answers.size === 1 && only ? only : W.varies;
}
