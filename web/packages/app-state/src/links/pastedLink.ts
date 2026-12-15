import type { LinkResolution } from "@cadenza/app-transport/api";

/** What a canonical address points at (R47). */
export type LinkKind = "artifact" | "public" | "shared";

/** A parsed Cadenza link: https://<host>/<a|p|s>/<id>. */
export interface ParsedLink {
  host: string;
  kind: LinkKind;
  id: string;
  /** The canonical address: /t/ becomes /a/, the scheme is filled in. */
  url: string;
}

const KINDS: Record<string, LinkKind> = { a: "artifact", t: "artifact", p: "public", s: "shared" };
const PATHS: Record<LinkKind, string> = { artifact: "a", public: "p", shared: "s" };
const ID = /^[A-Za-z0-9_-]{1,128}$/;

/**
 * Reads a pasted link the way the server does (internal/links.Parse): the
 * scheme may be missing, /t/ is the old artifact address, and a
 * cadenza://open?url=… link is unwrapped. Anything else is null.
 */
export function parseLink(raw: string): ParsedLink | null {
  let text = raw.trim();
  if (text.startsWith("cadenza://open?")) text = new URLSearchParams(text.slice("cadenza://open?".length)).get("url") ?? "";
  if (!text.includes("://")) text = `https://${text}`;
  let u: URL;
  try {
    u = new URL(text);
  } catch {
    return null;
  }
  if ((u.protocol !== "https:" && u.protocol !== "http:") || !u.host || u.username || u.password) return null;
  const parts = u.pathname.replace(/^\/+|\/+$/g, "").split("/");
  const kind = KINDS[parts[0] ?? ""];
  const id = parts[1] ?? "";
  if (!kind || parts.length !== 2 || !ID.test(id)) return null;
  const host = u.host.toLowerCase();
  return { host, kind, id, url: `${u.protocol}//${host}/${PATHS[kind]}/${id}` };
}

/** The address of the Open in Cadenza button: the app opens it like a pasted link. */
export function openInAppUrl(link: string): string {
  return `cadenza://open?url=${encodeURIComponent(link)}`;
}

/**
 * What the app does with a resolved link: open an artifact of its own, go to
 * a copy's page on its server, or explain why not.
 */
export type LinkOutcome = { open: string } | { visit: string } | { message: string; signIn?: boolean };

/** Turns links/resolve's answer into what to do, in the mock's words (R46). */
export function linkOutcome(r: LinkResolution): LinkOutcome {
  switch (r.state) {
    case "open":
      return r.kind === "artifact" ? { open: r.id } : { visit: r.url };
    case "read_only":
      return { visit: r.url };
    case "sign_in":
      return { message: `Sign in to ${r.host} to open this`, signIn: true };
    case "other_host":
      return { message: `${r.host} isn't one of your sources. Add it in Settings → Sources` };
    default:
      return { message: "Not found, or not on this server" };
  }
}

/** The text shown when what was pasted isn't a link at all. */
export const NOT_A_LINK = "That isn't a Cadenza link";
