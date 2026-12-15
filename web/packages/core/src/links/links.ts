// Links that open Cadenza (R45–R47, ADR-0013): every artifact has one web
// link; the app also answers cadenza:// links ("Open in Cadenza" and the
// sign-in return) and links pasted into search.

/** What a link points at. */
export type LinkTarget =
  | { kind: "artifact"; origin: string; id: string }
  | { kind: "public"; origin: string; id: string }
  | { kind: "shared"; origin: string; id: string }
  | { kind: "signin"; code: string; state: string };

/** A link target that has a web page. */
export type WebTarget = Exclude<LinkTarget, { kind: "signin" }>;

const ID = /^[A-Za-z0-9_-]{4,64}$/;

/** Web path prefix → kind. `/t/` is the v0.1 artifact address, still accepted. */
const PREFIXES: Record<string, WebTarget["kind"]> = { a: "artifact", t: "artifact", p: "public", s: "shared" };
const PATH_OF: Record<WebTarget["kind"], string> = { artifact: "a", public: "p", shared: "s" };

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

function parseWeb(u: URL): LinkTarget | null {
  if (u.protocol !== "https:" && u.protocol !== "http:") return null;
  const parts = u.pathname.split("/").filter(Boolean);
  if (parts[0] === "app" && parts[1] === "signin" && parts.length === 2) return signinFrom(u);
  const [prefix, id, ...rest] = parts;
  const kind = prefix ? PREFIXES[prefix] : undefined;
  if (!kind || !id || rest.length > 0 || !ID.test(id)) return null;
  return { kind, origin: u.origin, id };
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

/** parseAppLink reads a web link, a cadenza:// link or a sign-in return; anything else is null. */
export function parseAppLink(text: string): LinkTarget | null {
  const u = parseUrl(text.trim());
  if (!u) return null;
  return u.protocol === "cadenza:" ? parseApp(u) : parseWeb(u);
}

/** looksLikeLink tells the search box to treat what was typed or pasted as a link. */
export function looksLikeLink(text: string): boolean {
  return /^(https?|cadenza):\/\//i.test(text.trim());
}

/** webUrl is the one link that works everywhere for a target (R47). */
export function webUrl(target: WebTarget): string {
  return `${target.origin}/${PATH_OF[target.kind]}/${target.id}`;
}

/** openInCadenzaUrl is the cadenza:// link a web page's "Open in Cadenza" uses. */
export function openInCadenzaUrl(link: string): string {
  return `cadenza://open?url=${encodeURIComponent(link)}`;
}
