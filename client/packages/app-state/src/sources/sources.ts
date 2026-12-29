// The servers the phone app uses at once. Tokens are not kept here; they live in the phone's secure storage.
import { HOSTED_LINK_HOST, HOSTED_URL, sourceId } from "./address.ts";
import { checkServerUrl } from "./url.ts";

/** One account on one server. */
export interface Source {
  /** Stable id from the address it was added at: the host, with the port when there is one. It stays when the server moves. */
  id: string;
  /** What the library calls it; the owner may rename it on this device. */
  name: string;
  /** The server address, checked and normalized. */
  url: string;
  /** The address its id is from, once the server has moved to another one. */
  addedAs?: string;
  /** When it was added (ms), for ordering. */
  addedAt: number;
  /** Another device removed it, and it stays on this one while something written for it was not sent. */
  removedElsewhere?: true;
}

/**
 * What tells a source apart where you choose one: its address (host and port) when another source has the same
 * name, as two servers on one computer do; otherwise nothing.
 */
export function sourceHint(
  list: readonly { id: string; name: string }[],
  s: { id: string; name: string; url?: string; host?: string },
): string | undefined {
  const name = s.name.trim().toLowerCase();
  if (!list.some((o) => o.id !== s.id && o.name.trim().toLowerCase() === name)) return undefined;
  return s.host ?? (s.url ? sourceId(s.url) : s.id);
}

/** The address a source is stored and shown with: the hosted service by its web address. */
function sourceUrl(url: string): string {
  return sourceId(url) === HOSTED_LINK_HOST ? HOSTED_URL : url;
}

/**
 * The name a new source gets: "Cadenza Hosted" for the hosted service, else the host's first word ("cadenza.home.lan" → "Home").
 * @internal Exported for its tests.
 */
export function defaultName(url: string): string {
  if (sourceId(url) === HOSTED_LINK_HOST) return "Cadenza Hosted";
  const host = sourceId(url).replace(/:\d+$/, "");
  if (/^[\d.]+$/.test(host) || host.startsWith("[")) return host;
  const word = host.replace(/^cadenza\./, "").split(".")[0] ?? host;
  return word.charAt(0).toUpperCase() + word.slice(1);
}

/**
 * The name a new source gets next to the ones already there: the default, or with its port (else its whole host)
 * when another source already has that name, as two servers on one computer would.
 */
function newName(list: readonly Source[], url: string): string {
  const name = defaultName(url);
  if (!list.some((s) => s.name.trim().toLowerCase() === name.toLowerCase())) return name;
  const id = sourceId(url);
  const port = /:(\d+)$/.exec(id)?.[1];
  return port ? `${name}:${port}` : id;
}

/** The result of adding a source. */
export type AddSourceResult = { ok: true; list: Source[]; source: Source } | { ok: false; error: string };

/** Checks the address and appends a new source; the same server twice is refused. */
export function addSource(list: Source[], url: string, now: number, name?: string): AddSourceResult {
  const check = checkServerUrl(url);
  if (!check.ok) return { ok: false, error: check.error };
  const stored = sourceUrl(check.url);
  const at = sourceId(stored);
  if (list.some((s) => sourceId(s.url) === at)) return { ok: false, error: "That source is already in your list." };
  // A server that has moved away from here keeps its id, so another one here gets its own.
  let id = at;
  for (let n = 2; list.some((s) => s.id === id); n++) id = `${at}.${n}`;
  const source: Source = { id, name: name?.trim() || newName(list, stored), url: stored, addedAt: now };
  return { ok: true, list: [...list, source], source };
}

/** Gives a source a new name on this device; a blank name keeps the old one. */
export function renameSource(list: Source[], id: string, name: string): Source[] {
  const n = name.trim();
  if (!n) return list;
  return list.map((s) => (s.id === id ? { ...s, name: n } : s));
}

/** The source at another address: what is kept for it goes by its id, which stays. */
export function moveSource(s: Source, url: string): Source {
  const { addedAs, ...rest } = s;
  return sourceId(url) === s.id ? { ...rest, url } : { ...rest, url, addedAs: addedAs ?? s.url };
}

export function removeSource(list: Source[], id: string): Source[] {
  return list.filter((s) => s.id !== id);
}

/** Marks a source that another device removed; an ordinary one again without the mark. */
export function markRemovedElsewhere(list: Source[], id: string, removed: boolean): Source[] {
  return list.map((s) => {
    if (s.id !== id) return s;
    const { removedElsewhere: _was, ...ordinary } = s;
    return removed ? { ...ordinary, removedElsewhere: true } : ordinary;
  });
}

/** Puts the first added (your own server) first, then the hosted service, then the rest by when added. */
export function orderSources(list: Source[]): Source[] {
  const byAdded = [...list].sort((a, b) => a.addedAt - b.addedAt);
  const [first, ...rest] = byAdded;
  if (!first) return [];
  const hosted = HOSTED_LINK_HOST;
  return [first, ...rest.filter((s) => s.id === hosted), ...rest.filter((s) => s.id !== hosted)];
}

/** The source at an address, else the one that was added there and has moved. */
export function sourceForUrl(list: Source[], url: string): Source | undefined {
  const id = sourceId(url);
  return list.find((s) => sourceId(s.url) === id) ?? list.find((s) => s.id === id);
}

export function serializeSources(list: Source[]): string {
  return JSON.stringify(list);
}

function isSource(v: unknown): v is Source {
  if (!v || typeof v !== "object") return false;
  const s = v as Record<string, unknown>;
  return typeof s.id === "string" && typeof s.name === "string" && typeof s.url === "string" && typeof s.addedAt === "number";
}

/** Reads a stored list; anything unreadable gives an empty list. */
export function parseSources(text: string | null): Source[] {
  if (!text) return [];
  let v: unknown;
  try {
    v = JSON.parse(text);
  } catch {
    return [];
  }
  return Array.isArray(v) ? v.filter(isSource).map((s) => (s.id === HOSTED_LINK_HOST ? hostedSource(s) : s)) : [];
}

/** A hosted source saved under its API address, or with the old default name "Mutex", reads as it is added today. */
function hostedSource(s: Source): Source {
  return { ...s, url: HOSTED_URL, name: s.name === "Mutex" ? defaultName(HOSTED_URL) : s.name };
}
