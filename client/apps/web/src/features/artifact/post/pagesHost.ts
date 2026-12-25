// The web app's side of a paged post's address: which version it names, the link Copy link gives, and where the
// app's own bar ends.
import { addressPlace, placeSearch, queryWithPlace } from "@cadenza/app-state";

/** The parameter that names the version an address is about. */
const POST = "post";

/** The version an address asks for, if any. */
export function postInAddress(search: string): string | undefined {
  return new URLSearchParams(search).get(POST) ?? undefined;
}

/**
 * Makes the address name the version on screen when it names another one: the latest has the short address, and an
 * older one with pages names itself, so its pages keep their own addresses.
 */
export function nameVersion(post: { id: string; paged: boolean }, latest: string | undefined): void {
  if ((postInAddress(location.search) ?? latest) === post.id) return;
  const q = new URLSearchParams(location.search);
  q.delete(POST);
  if (post.paged && post.id !== latest) q.set(POST, post.id);
  history.replaceState(history.state, "", location.pathname + queryWithPlace(`?${q.toString()}`));
}

/** The part of the address that names the version and page on screen, for Copy link. */
export function placeQuery(search: string = location.search): string {
  return placeSearch(addressPlace(search));
}

const HEADER = ".page-h, .back-bar";
const QUESTIONS = ".cz-qtop";

/** Where a sticky bar ends once it sticks, also before it does; 0 when it shows nothing. */
function stuckEnd(bar: HTMLElement | null): number {
  const height = bar?.getBoundingClientRect().height ?? 0;
  return bar && height ? (parseFloat(getComputedStyle(bar).top) || 0) + height : 0;
}

/** Where the app's sticky bars end: a paged post's own bar and a part a link opens sit under them. */
export function barBottom(): number {
  return Math.max(...[HEADER, QUESTIONS].map((bar) => stuckEnd(document.querySelector<HTMLElement>(bar))));
}

/** Calls `changed` whenever those bars get another size, come or go; returns how to stop. */
export function watchBars(changed: () => void): () => void {
  if (typeof ResizeObserver !== "function") return () => undefined;
  let watched: Element[] = [];
  const observer = new ResizeObserver(() => {
    watch();
    changed();
  });
  // Another window width can bring another header: the one that left reports its last size, and the new one is found.
  const watch = () => {
    const bars = [...document.querySelectorAll(`${HEADER}, ${QUESTIONS}`)];
    for (const bar of watched) if (!bars.includes(bar)) observer.unobserve(bar);
    for (const bar of bars) if (!watched.includes(bar)) observer.observe(bar);
    watched = bars;
  };
  watch();
  return () => observer.disconnect();
}
