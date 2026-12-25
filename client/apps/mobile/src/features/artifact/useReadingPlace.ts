import { useEffect, useState } from "react";
import type { AddressPlace } from "@cadenza/app-state";
import type { ReadingPlace } from "../../lib/readingPlace";

/** Where you were on this screen, and the place its link named when you are back: a link opens its place once. */
export function useReadingPlace(given: ReadingPlace | undefined, at: AddressPlace | undefined) {
  const [none] = useState<ReadingPlace>({});
  const place = given ?? none;
  const [linked] = useState(() => (place.left ? at : undefined));
  useEffect(() => {
    place.left = true;
  }, [place]);
  return { place, linked };
}
