import { parseAppLink, sourceForUrl, webUrl, type Source } from "@cadenza/app-state";

/** Where a link takes the person (R46). */
export type LinkRoute =
  | { kind: "open"; source: string; id: string }
  | { kind: "sign-in"; origin: string; host: string }
  | { kind: "web"; url: string }
  | { kind: "ignore" }
  | { kind: "invalid" };

/**
 * routeLink decides what a link does: an artifact on a source you're
 * signed in to opens; one on a server you're not signed in to asks you to
 * sign in there ("Sign in to <server> to open this"); public and shared
 * pages open read-only on the web for now. A sign-in return is handled by
 * the sign-in that is waiting for it.
 */
export function routeLink(text: string, sources: Source[], signedIn: (id: string) => boolean): LinkRoute {
  const t = parseAppLink(text);
  if (!t) return { kind: "invalid" };
  if (t.kind === "signin") return { kind: "ignore" };
  if (t.kind !== "artifact") return { kind: "web", url: webUrl(t) };
  const s = sourceForUrl(sources, t.origin);
  if (s && signedIn(s.id)) return { kind: "open", source: s.id, id: t.id };
  return { kind: "sign-in", origin: t.origin, host: new URL(t.origin).host };
}
