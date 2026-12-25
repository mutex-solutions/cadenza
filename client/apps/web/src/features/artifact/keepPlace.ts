import { PLACE_EVENT, placeAt, placeMoved, readingLine } from "@cadenza/app-state/web";

/** The pieces of an artifact that can hold your place. */
const PIECES = "h1, .cz-ask, .post-head, .post-summary > *, .cz-attachment > *, .cz-slot > *, .cz-md > *, .reply";

/** The pieces on screen: of files side by side, only the one that shows. The column's padding shows nothing. */
function piecesOf(column: HTMLElement): HTMLElement[] {
  const track = column.querySelector(".cz-track");
  const shows = track?.getBoundingClientRect();
  return [...column.querySelectorAll<HTMLElement>(PIECES)].filter((el) => {
    if (!shows || !track?.contains(el)) return true;
    const { left } = el.getBoundingClientRect();
    return left >= shows.left - 1 && left < shows.right;
  });
}

/** Runs a change that lays the artifact out anew and scrolls so what you were reading stays where it was. */
export function keepPlace(column: HTMLElement | null, change: () => void): void {
  const tell = () => document.dispatchEvent(new Event(PLACE_EVENT));
  tell();
  const line = readingLine({ height: window.innerHeight, scrolled: window.scrollY, page: document.documentElement.scrollHeight });
  const place = column ? placeAt(piecesOf(column), line) : undefined;
  // At the top the title stays in view, unless a later file shows there: the ones before it may come to stand above it.
  const later = (place?.piece as HTMLElement | undefined)?.closest(".cz-attachment ~ .cz-attachment");
  const moves = window.scrollY > 0 || later;
  change();
  if (place && moves) window.scrollBy({ top: placeMoved(place), behavior: "instant" });
  tell();
}
