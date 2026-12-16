// Safe same-origin return paths after sign-in, and carrying one across the
// email-link round trip.
const STORAGE_KEY = "cadenza.signinReturn";
const RETURN_TTL = 15 * 60_000;

/** A strictly relative path on this server, normalized, or undefined. */
function safePath(p: string | null | undefined): string | undefined {
  if (!p || !p.startsWith("/") || p.startsWith("//") || p.includes("\\")) return undefined;
  for (let i = 0; i < p.length; i++) {
    const c = p.charCodeAt(i);
    if (c < 0x20 || c === 0x7f) return undefined;
  }
  try {
    const u = new URL(p, location.origin);
    if (u.origin !== location.origin) return undefined;
    const out = u.pathname + u.search + u.hash;
    // Dot segments can collapse to a protocol-relative path.
    if (out.startsWith("//") || out.startsWith("\\")) return undefined;
    return out;
  } catch {
    return undefined;
  }
}

/** The ?return= path in a query string, or undefined when it is not safe. */
export function safeReturn(search: string): string | undefined {
  return safePath(new URLSearchParams(search).get("return"));
}

/** Remembers a return path for the emailed sign-in link, or forgets it. */
export function rememberReturn(path: string | undefined): void {
  try {
    if (path) localStorage.setItem(STORAGE_KEY, JSON.stringify({ path, at: Date.now() }));
    else localStorage.removeItem(STORAGE_KEY);
  } catch {
    /* private mode */
  }
}

/** Reads and consumes the remembered return path, if it is still safe and fresh. */
export function takeReturn(now = Date.now()): string | undefined {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    localStorage.removeItem(STORAGE_KEY);
    if (!raw) return undefined;
    const v = JSON.parse(raw) as { path?: unknown; at?: unknown };
    if (typeof v.path !== "string" || typeof v.at !== "number") return undefined;
    if (now < v.at || now - v.at > RETURN_TTL) return undefined;
    return safePath(v.path);
  } catch {
    return undefined;
  }
}
