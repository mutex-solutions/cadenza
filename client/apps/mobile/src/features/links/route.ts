import { doorUrl, parseAppLink, sourceForUrl, webUrl, type AddressPlace, type PagePlace, type Source } from "@cadenza/app-state";

/** Where a link takes the person. */
export type LinkRoute =
  /** at and place: the version and page the link names. */
  | { kind: "open"; source: string; id: string; at?: AddressPlace }
  | { kind: "shared"; source: string; slug: string; place?: PagePlace }
  /** A link to somebody's artifact itself; url is its page on the web. */
  | { kind: "door"; source: string; origin: string; token: string; url: string }
  | { kind: "sign-in"; origin: string; host: string }
  | { kind: "web"; url: string }
  | { kind: "ignore" }
  | { kind: "invalid" };

/**
 * routeLink decides what a link does: open an artifact or a copy sent to you on a signed-in source, ask to sign in to
 * another server, or open a public page on the web. rowSource is the source whose library holds the copy, when one does:
 * its link can carry another address than the one this phone uses. A sign-in return is handled by the sign-in waiting for it.
 */
export function routeLink(text: string, sources: Source[], signedIn: (id: string) => boolean, rowSource?: string): LinkRoute {
  const t = parseAppLink(text.includes("://") ? text : `https://${text.trim()}`);
  if (!t) return { kind: "invalid" };
  if (t.kind === "signin") return { kind: "ignore" };
  if (t.kind === "public") return { kind: "web", url: webUrl(t) };
  const source = rowSource ?? sourceForUrl(sources, t.origin)?.id;
  if (source && signedIn(source)) {
    if (t.kind === "door") return { kind: "door", source, origin: t.origin, token: t.token, url: doorUrl(t) };
    if (t.kind === "shared") return { kind: "shared", source, slug: t.id, ...(t.place ? { place: t.place } : {}) };
    const { post, place } = t;
    return { kind: "open", source, id: t.id, ...(post || place ? { at: { post, place } } : {}) };
  }
  return { kind: "sign-in", origin: t.origin, host: new URL(t.origin).host };
}
