// A paged post in a browser: the address names the page on screen, and the browser's Back and Forward move through the
// pages that were opened. The web app names a version, page and part (?post=&page=&part=); a copy's page has only
// #page/part, which a browser without script follows by itself.
import { parsePlace, placeFromQuery, placeTarget, queryWithPlace, type PagePlace } from "@cadenza/app-state";
import type { PageMove, PagesHost, PostViewer } from "./types.ts";

/** The parameter that names the version an address is about. */
const POST = "post";

/** What a history entry keeps besides its address: how many steps into the pages it is, and whether Contents is open. */
interface Entry {
  czPages?: number;
  czContents?: boolean;
}

const entry = (): Entry => (history.state && typeof history.state === "object" ? (history.state as Entry) : {});
const stepsHere = () => entry().czPages ?? 0;

export interface AddressOptions {
  /** The version on screen, where an address can name one; a copy has only one. */
  post?: string;
  /** Whether that version is the latest: the one an address without a version is about. */
  latest?: () => boolean;
  /** The id of the first page. */
  first: string | undefined;
  /** The viewer, once it is drawn. */
  viewer: () => Pick<PostViewer, "openPage" | "pageBack" | "pressPage"> | null;
  /** How much of the top of the screen the host's own bars cover. */
  head?: () => number;
  /** Calls back whenever that changes, until the function it returns is called. */
  onHead?: (changed: () => void) => () => void;
  missing?: string;
}

/** What the viewer needs to show a post as pages in step with the address, and `stop` to end it. */
export function pagesInAddress(o: AddressOptions): { host: PagesHost; stop: () => void } {
  const asked = () => new URLSearchParams(location.search).get(POST);
  const path = location.pathname;
  const latest = () => o.latest?.() ?? true;
  /** Whether the address is about this version; one that names none is about the latest. */
  const mine = () => !o.post || (asked() ? asked() === o.post : latest());
  const keepPost = !!o.post && asked() === o.post;
  const placeHere = () => (o.post ? placeFromQuery(location.search) : parsePlace(location.hash));
  // The first page alone is the version itself.
  const address = (place: PagePlace | undefined, withPost: boolean): string => {
    if (!o.post) return location.pathname + location.search + (place ? `#${placeTarget(place)}` : "");
    const q = new URLSearchParams(location.search);
    if (place || withPost || !latest()) q.set(POST, o.post);
    else q.delete(POST);
    return location.pathname + queryWithPlace(`?${q.toString()}`, place);
  };
  let last: Pick<PageMove, "page" | "part" | "depth" | "contents"> = { page: o.first ?? "", depth: 0, contents: false };
  // The steps taken before this viewer was there (a reload): the entry counts them, the viewer doesn't.
  let before = stepsHere();
  let moving = false;
  let leaving = false;
  const onMove = (m: PageMove) => {
    last = m;
    if (m.how === "back") return;
    const place = m.index === 0 && !m.part ? undefined : { page: m.page, ...(m.part ? { part: m.part } : {}) };
    const state = { ...(history.state as object | null), czPages: before + m.depth, czContents: m.contents };
    if (m.how === "push" && !moving) history.pushState(state, "", address(place, keepPost));
    else history.replaceState(state, "", address(place, keepPost));
  };
  /** Opens what the entry on screen names, as a new step after Forward, so that Back has its place to return to. */
  const openEntry = (forward: boolean, exact: boolean) => {
    const v = o.viewer();
    const want = placeHere() ?? (o.first ? { page: o.first } : undefined);
    if (!v || !want) return;
    if (entry().czContents) {
      if (last.contents) return;
      if (want.page !== last.page) v.openPage(want, "replace");
      // Opening it is a step for the viewer, but no new entry.
      before--;
      v.pressPage("contents");
    } else if (last.contents || want.page !== last.page || (!exact && want.part !== last.part)) {
      if (forward) before--;
      v.openPage(want, forward ? "push" : "replace");
    }
  };
  // Back undoes the steps the entry left behind, each to its exact place; Forward, or an entry from before a reload,
  // opens what the entry names.
  const onPop = () => {
    leaving = false;
    const v = o.viewer();
    if (!v || location.pathname !== path || !mine()) return;
    moving = true;
    const by = stepsHere() - before - last.depth;
    let undone = 0;
    while (undone < -by && v.pageBack()) undone++;
    before = stepsHere() - last.depth;
    openEntry(by > 0, undone > 0);
    moving = false;
  };
  window.addEventListener("popstate", onPop);
  const at = mine() ? placeHere() : undefined;
  return {
    host: {
      ...(at ? { at } : {}),
      ...(o.head ? { head: o.head } : {}),
      ...(o.onHead ? { onHead: o.onHead } : {}),
      ...(o.missing ? { missing: o.missing } : {}),
      onMove,
      // A second press before the browser has gone back would leave the artifact.
      back: () => {
        if (leaving) return;
        leaving = true;
        history.back();
      },
      href: (place) => address(place, true),
    },
    stop: () => window.removeEventListener("popstate", onPop),
  };
}
