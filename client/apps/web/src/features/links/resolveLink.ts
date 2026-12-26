// Where a pasted link leads: asked of the source it is on, when that is one of yours, and otherwise of this server.
import { doorUrl, parseAppLink } from "@cadenza/app-state";
import { NOT_A_LINK, linkOutcome, parseLink } from "@cadenza/app-state/web";
import type { Client } from "@cadenza/app-transport";
import { artifactPath } from "../../app/router.tsx";
import type { Services } from "../../app/services.tsx";

/** An artifact path in this app, another page, a copy to accept first (on the server `client` talks to), or why it can't open. */
export type LinkResult =
  | { path: string }
  | { href: string; title?: string }
  | { message: string; otherHost?: string }
  | { pending: string; title?: string; client: Client };

export async function resolveLink({ client: home, sources }: Pick<Services, "client" | "sources">, raw: string): Promise<LinkResult> {
  const link = parseLink(raw);
  if (!link) {
    // Go straight to acceptance. A door token belongs neither in resolve nor in Recently viewed.
    const target = parseAppLink(raw.includes("://") ? raw : `https://${raw.trim()}`);
    return target?.kind === "door" ? { href: doorUrl(target) } : { message: NOT_A_LINK };
  }
  // A source's id is its host.
  const source = sources.getState().sources.find((v) => v.source.id === link.host)?.source;
  const base = source ? `/sources/${encodeURIComponent(source.id)}` : "";
  const url = source ? source.url + new URL(link.url).pathname : link.url;
  // The page the link names stays named; the server is asked only about the artifact.
  const place = link.place ?? "";
  // The source's own screen asks to sign in; a copy opens on its server, which does too.
  const there: LinkResult = link.kind === "artifact" ? { path: base + artifactPath(link.id) + place } : { href: url + place };
  const client = source ? sources.scope(source.id)?.client : home;
  if (!client) return there;
  const res = await client.call("link-resolve", { query: { url } });
  const out = linkOutcome(res);
  if ("open" in out) return { path: base + artifactPath(out.open) + place };
  if ("visit" in out) {
    const href = out.visit + (place.startsWith("#") ? place : "");
    return res.title ? { href, title: res.title } : { href };
  }
  if ("pending" in out) return { ...out, client };
  // A source may know itself by another name than the one it was added with.
  return source && "otherHost" in out ? there : out;
}
