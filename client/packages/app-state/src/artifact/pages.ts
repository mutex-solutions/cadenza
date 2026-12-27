// The pages of a paged post: the map beside its flat list of parts, the place a link or an address names, and the
// words that name a page. The same on the web, the phone and a copy's page.
import type { PostView, Spot } from "@cadenza/app-transport/api";

/** One page: its id, its title and the names of its parts, in order. */
export interface PageEntry {
  id: string;
  title: string;
  /** A heading Contents shows over this page and the ones after it that have the same. */
  group?: string;
  parts: string[];
}

/** A page, or one part on it. */
export interface PagePlace {
  page: string;
  part?: string;
}

const PAGE_ID = /^[a-z][a-z0-9_-]{0,39}$/;
const PART_NAME = /^[a-z][a-z0-9_]{0,39}$/;

const text = (v: unknown): string => (typeof v === "string" ? v : "");

/** The page map of an attachment's data; empty when it has none, so it draws as one flat list. */
export function pagesOf(data: unknown): PageEntry[] {
  const raw = (data as { pages?: unknown } | null | undefined)?.pages;
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  const pages: PageEntry[] = [];
  for (const p of raw as { id?: unknown; title?: unknown; group?: unknown; slots?: unknown }[]) {
    const id = text(p?.id);
    if (!PAGE_ID.test(id) || seen.has(id)) continue;
    seen.add(id);
    const parts = Array.isArray(p.slots) ? p.slots.filter((s): s is string => typeof s === "string") : [];
    const group = text(p.group);
    pages.push({ id, title: text(p.title) || id, parts, ...(group ? { group } : {}) });
  }
  return pages;
}

/** The page a part is on. */
export function pageOfPart(pages: readonly PageEntry[], part: string | undefined): PageEntry | undefined {
  return part ? pages.find((p) => p.parts.includes(part)) : undefined;
}

/** What a link inside a post names: "plan" or "plan/checks", with or without the "#". */
export function parsePlace(target: string | null | undefined): PagePlace | undefined {
  const [page = "", part, more] = (target ?? "").replace(/^#/, "").split("/");
  if (!PAGE_ID.test(page) || more !== undefined) return undefined;
  if (part === undefined) return { page };
  return PART_NAME.test(part) ? { page, part } : undefined;
}

/** A place as a link inside a post writes it: "plan/checks". */
export function placeTarget(place: PagePlace): string {
  return place.part ? `${place.page}/${place.part}` : place.page;
}

/** The place an address names (?page=plan&part=checks), if any. */
export function placeFromQuery(search: string): PagePlace | undefined {
  const q = new URLSearchParams(search);
  const page = q.get("page");
  if (!page) return undefined;
  return parsePlace(q.get("part") ? `${page}/${q.get("part")}` : page) ?? parsePlace(page);
}

/** A query string with the place set, or taken out when there is none; other parameters stay. */
export function queryWithPlace(search: string, place?: PagePlace): string {
  const q = new URLSearchParams(search);
  q.delete("page");
  q.delete("part");
  if (place) {
    q.set("page", place.page);
    if (place.part) q.set("part", place.part);
  }
  const s = q.toString();
  return s ? `?${s}` : "";
}

/** What an artifact's address names: a version, and a page or part of it. */
export interface AddressPlace {
  post?: string;
  place?: PagePlace;
}

/** Reads the version and place an artifact's address names (?post=&page=&part=); what isn't allowed is left out. */
export function addressPlace(search: string): AddressPlace {
  const post = new URLSearchParams(search).get("post") ?? "";
  const place = placeFromQuery(search);
  return { ...(/^[A-Za-z0-9_-]{1,64}$/.test(post) ? { post } : {}), ...(place ? { place } : {}) };
}

/** The query that names a version and place. */
export function placeSearch({ post, place }: AddressPlace): string {
  return queryWithPlace(post ? `?post=${encodeURIComponent(post)}` : "", place);
}

/** The pages of a version: those of its first paged attachment. */
export function postPages(post?: Pick<PostView, "attachments">): PageEntry[] {
  for (const a of post?.attachments ?? []) {
    const pages = pagesOf(a.data);
    if (pages.length) return pages;
  }
  return [];
}

/** The page and part a pin on a paged version is at; none on a version without pages. */
export function placeOfSpot(spot: Spot, post?: Pick<PostView, "attachments">): PagePlace | undefined {
  const page = pageOfPart(pagesOf(post?.attachments.find((a) => a.index === spot.attachment)?.data), spot.block);
  return page && { page: page.id, part: spot.block };
}

/** What sharing says about a version with n pages: a link to one page still shares them all. */
export function pagesLine(n: number): string {
  return n > 1 ? `All ${n} pages are shared, including collapsed parts.` : "";
}

/** The same line for a version the app has read. */
export function sharedPagesLine(post?: Pick<PostView, "attachments">): string {
  return pagesLine(postPages(post).length);
}
