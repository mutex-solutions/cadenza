// Where new things made on this phone go: canvases, uploads and what other apps share into it. The choice is kept on
// this phone as text: "" asks when there are several, "source:<id>" names a source, ASK_AGAIN asks even with one left.
// The prefix leaves room for places that aren't a source.
import type { Source } from "@cadenza/app-state";

const SOURCE = "source:";

/** The default source was removed: the phone asks once more, so the next one isn't taken without a word. */
export const ASK_AGAIN = "ask";

export const placeOfSource = (id: string): string => SOURCE + id;

/** The sources signed in to on this phone: only these can take something new. */
export function placesOf(sources: { list: Source[] | undefined; conns: Record<string, { signedIn: boolean }> }): Source[] {
  return (sources.list ?? []).filter((s) => sources.conns[s.id]?.signedIn);
}

/**
 * The source something new goes to, or undefined when the phone has to ask. A chosen source that is signed out or gone is
 * asked about even when one other is left: another is never picked in its place. A note can also stay on this phone
 * only (`orPhone`), so with one source there is still something to choose.
 */
export function startPlace(sources: Parameters<typeof placesOf>[0], saved: string, orPhone = false): string | undefined {
  const places = placesOf(sources);
  if (!saved && orPhone) return undefined;
  if (!saved) return places.length === 1 ? places[0]?.id : undefined;
  return places.find((s) => placeOfSource(s.id) === saved)?.id;
}
