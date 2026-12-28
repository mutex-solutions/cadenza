// Links the phone app opens: web links, cadenza:// links ("Open in Cadenza", the sign-in return) and pasted links.
import { addressPlace, parsePlace, placeSearch, placeTarget, type PagePlace } from "../artifact/pages.ts";
import { everyObjectHas, KIND_OF_PREFIX, PREFIX_OF_KIND } from "./kinds.ts";

/** What a link points at. */
export type LinkTarget =
  /** post is the version the link names, place the page or part of it. */
  | { kind: "artifact"; origin: string; id: string; post?: string; place?: PagePlace }
  | { kind: "public"; origin: string; id: string; place?: PagePlace }
  | { kind: "shared"; origin: string; id: string; place?: PagePlace }
  /** A link to somebody's artifact itself. The token is a secret: it is kept nowhere, also not in Recently viewed. */
  | { kind: "door"; origin: string; token: string }
  | { kind: "signin"; code: string; state: string };

/** A link target that has a web page. */
export type WebTarget = Exclude<LinkTarget, { kind: "signin" | "door" }>;

const ID = /^[A-Za-z0-9_-]{4,64}$/;

function parseUrl(text: string): URL | null {
  try {
    return new URL(text);
  } catch {
    return null;
  }
}

function signinFrom(u: URL): LinkTarget | null {
  const code = u.searchParams.get("code");
  const state = u.searchParams.get("state");
  return code && state ? { kind: "signin", code, state } : null;
}

function withPlace<T extends WebTarget>(t: T, place: PagePlace | undefined): T {
  return place ? { ...t, place } : t;
}

function parseWeb(u: URL): LinkTarget | null {
  if (u.protocol !== "https:" && u.protocol !== "http:") return null;
  const parts = u.pathname.split("/").filter(Boolean);
  if (parts[0] === "app" && parts[1] === "signin" && parts.length === 2) return signinFrom(u);
  const [prefix, id, ...rest] = parts;
  if (parts.some(everyObjectHas)) return null;
  if (prefix === "l") return id && !rest.length && ID.test(id) ? { kind: "door", origin: u.origin, token: id } : null;
  const kind = prefix ? KIND_OF_PREFIX[prefix] : undefined;
  if (!kind || !id || rest.length > 0 || !ID.test(id)) return null;
  if (kind !== "artifact") return withPlace({ kind, origin: u.origin, id }, parsePlace(u.hash));
  return { kind, origin: u.origin, id, ...addressPlace(u.search) };
}

function parseApp(u: URL): LinkTarget | null {
  // cadenza://open?url=…, cadenza://signin?…, cadenza://a/<id>?origin=…
  const route = [u.host, ...u.pathname.split("/")].filter(Boolean);
  if (route[0] === "signin" && route.length === 1) return signinFrom(u);
  if (route[0] === "open" && route.length === 1) {
    const inner = parseUrl(u.searchParams.get("url") ?? "");
    return inner ? parseWeb(inner) : null;
  }
  const origin = parseUrl(u.searchParams.get("origin") ?? "");
  if (!origin || route.length !== 2) return null;
  const web = parseUrl(`${origin.origin}/${route.join("/")}`);
  return web ? parseWeb(web) : null;
}

/** Reads a web link, a cadenza:// link or a sign-in return; anything else is null. */
export function parseAppLink(text: string): LinkTarget | null {
  const u = parseUrl(text.trim());
  if (!u) return null;
  return u.protocol === "cadenza:" ? parseApp(u) : parseWeb(u);
}

/** Tells the search box to treat what was typed or pasted as a link. */
export function looksLikeLink(text: string): boolean {
  return /^(https?|cadenza):\/\//i.test(text.trim());
}

/** The web page of a link to somebody's artifact. */
export const doorUrl = (t: { origin: string; token: string }): string => `${t.origin}/l/${t.token}`;

/** The one link that works everywhere for a target. A copy's place goes after the #, which also works without script. */
export function webUrl(target: WebTarget): string {
  const url = `${target.origin}/${PREFIX_OF_KIND[target.kind]}/${target.id}`;
  if (target.kind !== "artifact") return target.place ? `${url}#${placeTarget(target.place)}` : url;
  return url + placeSearch(target);
}
