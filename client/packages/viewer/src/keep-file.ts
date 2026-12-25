// A post with several files shows them one at a time when it is narrow and one under the other when it is wide.
// Going from one to the other, in a window you resize or an artifact you widen, keeps the file you were reading.
import { PLACE_EVENT, placeAt, placeMoved, readingLine, type ReadingPlace as Place } from "@cadenza/app-state/web";

interface Current {
  get(): number;
  set(i: number): void;
}

/** Follows the file you read while they are stacked, and brings it back when that changes. Returns a stop. */
export function keepFile(track: HTMLElement, files: HTMLElement[], current: Current): () => void {
  const doc = track.ownerDocument;
  const win = doc.defaultView as (Window & typeof globalThis) | null;
  const [first, second] = files;
  if (!first || !second || !win || typeof win.ResizeObserver !== "function") return () => undefined;
  const line = () => readingLine({ height: win.innerHeight, scrolled: win.scrollY, page: doc.documentElement.scrollHeight });
  let width = 0;
  let stacked = false;
  let place: Place | undefined;

  /** Remembers what you read in the file you are on. At the top of the page with the first file, the title holds. */
  const remember = () => {
    const file = files[current.get()];
    const read = file && (file !== first || win.scrollY > 0);
    place = read ? placeAt([...file.querySelectorAll(":scope > *, .cz-slot > *, .cz-md > *")], line()) : undefined;
  };
  const follow = () => {
    if (stacked) current.set(files.filter((f) => f.getBoundingClientRect().top <= line()).length - 1);
    remember();
  };
  /** After another width: the same file, at the same height unless the page was already put back. Says if there was one. */
  const settle = (placed: boolean): boolean => {
    // Only the width: a picture that loads changes the height, and that must not stop a swipe. Hidden, it has none.
    if (track.clientWidth === width || track.clientWidth === 0) return false;
    width = track.clientWidth;
    const were = stacked;
    stacked = second.offsetTop > first.offsetTop;
    const file = files[current.get()];
    if (file && !stacked) track.scrollLeft = file.offsetLeft - first.offsetLeft;
    // In a window that got lower, the place may have been under its new bottom.
    if (place && were !== stacked && !placed)
      win.scrollBy({ top: placeMoved(place) + Math.max(0, place.y - win.innerHeight), behavior: "instant" });
    remember();
    return true;
  };

  const onScroll = () => {
    if (!settle(false)) follow();
  };
  const onPlace = () => {
    if (!settle(true)) follow();
  };
  const observer = new win.ResizeObserver(() => {
    if (!settle(false)) remember();
  });
  observer.observe(track);
  // What stands above the files moves them too.
  observer.observe(doc.body);
  // A page scroll and a swipe to another file.
  for (const el of [doc, track]) el.addEventListener("scroll", onScroll, { passive: true });
  doc.addEventListener(PLACE_EVENT, onPlace);
  return () => {
    observer.disconnect();
    for (const el of [doc, track]) el.removeEventListener("scroll", onScroll);
    doc.removeEventListener(PLACE_EVENT, onPlace);
  };
}
