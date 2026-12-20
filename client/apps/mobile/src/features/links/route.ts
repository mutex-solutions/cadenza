import { parseAppLink, sourceForUrl, webUrl, type Source } from "@cadenza/app-state";

/** Where a link takes the person. */
export type LinkRoute =
  | { kind: "open"; source: string; id: string }
  | { kind: "sign-in"; origin: string; host: string }
  | { kind: "web"; url: string }
  | { kind: "ignore" }
  | { kind: "invalid" };

/**
 * routeLink decides what a link does: open an artifact on a signed-in source, ask to sign in to another server, or open
 * public and shared pages read-only on the web. A sign-in return is handled by the sign-in waiting for it.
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
