// The servers the phone app uses at once (R43, R96, ADR-0022): your own
// server first, cadenza.mutex.solutions next, then others in the order added.
// Tokens are not kept here; they live in the phone's secure storage.
import { checkServerUrl } from "./url.ts";

/** The hosted Cadenza service. */
export const HOSTED_URL = "https://cadenza.mutex.solutions";

/** One account on one server. */
export interface Source {
  /** Stable id from the address: the host, with the port when there is one. */
  id: string;
  /** What the library calls it; the owner may rename it on this device. */
  name: string;
  /** The server address, checked and normalized. */
  url: string;
  /** When it was added (ms), for ordering. */
  addedAt: number;
}

/** sourceId is the stable id for a server address: its host (and port), lowercase. */
export function sourceId(url: string): string {
  try {
    return new URL(url).host.toLowerCase();
  } catch {
    return url.trim().toLowerCase();
  }
}

/**
 * defaultName is the name a new source gets: "Mutex" for the hosted service, else the host's first word ("cadenza.home.lan" → "Home").
 * @internal Exported for its tests.
 */
export function defaultName(url: string): string {
  if (sourceId(url) === sourceId(HOSTED_URL)) return "Mutex";
  const host = sourceId(url).replace(/:\d+$/, "");
  if (/^[\d.]+$/.test(host) || host.startsWith("[")) return host;
  const word = host.replace(/^cadenza\./, "").split(".")[0] ?? host;
  return word.charAt(0).toUpperCase() + word.slice(1);
}

/** The result of adding a source. */
export type AddSourceResult = { ok: true; list: Source[]; source: Source } | { ok: false; error: string };

/** addSource checks the address and appends a new source; the same server twice is refused. */
export function addSource(list: Source[], url: string, now: number, name?: string): AddSourceResult {
  const check = checkServerUrl(url);
  if (!check.ok) return { ok: false, error: check.error };
  const id = sourceId(check.url);
  if (list.some((s) => s.id === id)) return { ok: false, error: "That source is already in your list." };
  const source: Source = { id, name: name?.trim() || defaultName(check.url), url: check.url, addedAt: now };
  return { ok: true, list: [...list, source], source };
}

/** renameSource gives a source a new name on this device; a blank name keeps the old one. */
export function renameSource(list: Source[], id: string, name: string): Source[] {
  const n = name.trim();
  if (!n) return list;
  return list.map((s) => (s.id === id ? { ...s, name: n } : s));
}

/** removeSource drops a source from the list. */
export function removeSource(list: Source[], id: string): Source[] {
  return list.filter((s) => s.id !== id);
}

/** orderSources puts the first added (your own server) first, then the hosted service, then the rest by when added. */
export function orderSources(list: Source[]): Source[] {
  const byAdded = [...list].sort((a, b) => a.addedAt - b.addedAt);
  const [first, ...rest] = byAdded;
  if (!first) return [];
  const hosted = sourceId(HOSTED_URL);
  return [first, ...rest.filter((s) => s.id === hosted), ...rest.filter((s) => s.id !== hosted)];
}

/** sourceForUrl finds the source a link or address belongs to, by origin. */
export function sourceForUrl(list: Source[], url: string): Source | undefined {
  const id = sourceId(url);
  return list.find((s) => s.id === id);
}

/** serializeSources turns the list into text for storage. */
export function serializeSources(list: Source[]): string {
  return JSON.stringify(list);
}

function isSource(v: unknown): v is Source {
  if (!v || typeof v !== "object") return false;
  const s = v as Record<string, unknown>;
  return typeof s.id === "string" && typeof s.name === "string" && typeof s.url === "string" && typeof s.addedAt === "number";
}

/** parseSources reads a stored list; anything unreadable gives an empty list. */
export function parseSources(text: string | null): Source[] {
  if (!text) return [];
  let v: unknown;
  try {
    v = JSON.parse(text);
  } catch {
    return [];
  }
  return Array.isArray(v) ? v.filter(isSource) : [];
}
