// Where a person was in an artifact, for as long as its screen is among the ones Back leads through: another screen on
// top, then Back, shows the same version, page and question again. An artifact opened anew starts fresh.
import type { PagePlace } from "@cadenza/app-state";

export interface ReadingPlace {
  /** It was open before. */
  left?: boolean;
  /** The version picked, the one followed, and the one it stays on. */
  picked?: string;
  following?: string;
  stayed?: string;
  page?: PagePlace;
  question?: string;
  /** How far the screen was scrolled. */
  y?: number;
}

const places = new WeakMap<object, ReadingPlace>();

/** The place kept with one screen of the stack; the screen that shows it writes to it. */
export function placeOn(entry: object): ReadingPlace {
  const place = places.get(entry) ?? {};
  places.set(entry, place);
  return place;
}
