import type { LinkResolution } from "@cadenza/app-transport/api";
import { addressPlace, parsePlace, placeSearch, placeTarget } from "../artifact/pages.ts";
import { everyObjectHas, KIND_OF_PREFIX, PREFIX_OF_KIND, type LinkKind } from "./kinds.ts";

/** A parsed Cadenza link: https://<host>/<a|p|s>/<id>. */
export interface ParsedLink {
  host: string;
  kind: LinkKind;
  id: string;
  /** The canonical address: /t/ becomes /a/, the scheme is filled in. */
  url: string;
  /** What the link names in it, as it goes after the address: a version and page (?…), or a copy's page (#…). */
  place?: string;
}

function placeIn(u: URL, kind: LinkKind): string {
  if (kind === "artifact") return placeSearch(addressPlace(u.search));
  const place = parsePlace(u.hash);
  return place ? `#${placeTarget(place)}` : "";
}

const ID = /^[A-Za-z0-9_-]{1,128}$/;

/** Reads a pasted link the way the server does (internal/usecase/links.Parse); anything else is null. */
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
  if (parts.some(everyObjectHas)) return null;
  const kind = KIND_OF_PREFIX[parts[0] ?? ""];
  const id = parts[1] ?? "";
  if (!kind || parts.length !== 2 || !ID.test(id)) return null;
  const host = u.host.toLowerCase();
  const place = placeIn(u, kind);
  return { host, kind, id, ...(place ? { place } : {}), url: `${u.protocol}//${host}/${PREFIX_OF_KIND[kind]}/${id}` };
}

/** The address of the Open in Cadenza button: the app opens it like a pasted link. */
export function openInAppUrl(link: string): string {
  return `cadenza://open?url=${encodeURIComponent(link)}`;
}

/** What the app does with a resolved link: open it, visit a copy's page, or explain why not. */
export type LinkOutcome =
  | { open: string }
  | { visit: string }
  | { message: string; signIn?: boolean }
  /** The link is on a server that isn't this one: the app may know it as another source, or offer to add it. */
  | { message: string; otherHost: string }
  /** A /s link sent to you that you haven't accepted: answer the share request (shared-decide) with this id. */
  | { pending: string; title?: string };

const NOT_FOUND = { message: "Not found, or not on this server" };

/**
 * The page to visit. The answer may come from another person's server, and the app goes where it says: only a
 * Cadenza web link will do, never a script or another scheme.
 */
function visit(url: string): LinkOutcome {
  const link = parseLink(url);
  return link ? { visit: link.url } : NOT_FOUND;
}

/** Turns links/resolve's answer into what to do. */
export function linkOutcome(r: LinkResolution): LinkOutcome {
  switch (r.state) {
    case "open":
      if (r.kind !== "artifact") return visit(r.url);
      return ID.test(r.id) ? { open: r.id } : NOT_FOUND;
    case "pending":
      return r.share_id ? { pending: r.share_id, ...(r.title ? { title: r.title } : {}) } : NOT_FOUND;
    case "read_only":
      return visit(r.url);
    case "sign_in":
      return { message: `Sign in to ${r.host} to open this`, signIn: true };
    case "other_host":
      return { message: `${r.host} isn't one of your sources. Add it in Settings → Sources`, otherHost: r.host };
    default:
      return NOT_FOUND;
  }
}

/** The text shown when what was pasted isn't a link at all. */
export const NOT_A_LINK = "That isn't a Cadenza link";
