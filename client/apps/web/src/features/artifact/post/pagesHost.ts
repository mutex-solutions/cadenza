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

/** Where the app's sticky bar ends: a part a link opens sits under it. */
export function barBottom(): number {
  return Math.max(0, document.querySelector(".page-h, .back-bar")?.getBoundingClientRect().bottom ?? 0);
}
