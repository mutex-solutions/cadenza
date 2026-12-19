// Wire contract of the LAN discovery protocol (shared with the server's
// multicast responder). This file only validates and normalises announces:
// every announce is a hint, never a reason to connect on its own.

import { isLanHost } from "@cadenza/app-state";

/** @internal Exported for its tests. The protocol version in every multicast packet. */
export const PROTOCOL_VERSION = 1;

/** @internal Exported for its tests. Largest datagram the discovery socket accepts. */
export const MAX_ANNOUNCE_BYTES = 2048;

/** @internal Exported for its tests. Longest display name accepted from an announce. */
export const MAX_NAME_LENGTH = 128;

/** @internal Exported for its tests. Longest server address accepted from an announce. */
export const MAX_URL_LENGTH = 512;

/** @internal Exported for its tests. Longest server id accepted from an announce. */
export const MAX_SERVER_ID_LENGTH = 128;

type ServerMode = "local" | "public";

/** A Cadenza server found on the local network. */
export interface DiscoveredServer {
  serverId: string;
  name: string;
  mode: ServerMode;
  url: string;
  version: string;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Control characters, zero-width marks and bidi overrides/isolates. */
function isUnsafeNameChar(codePoint: number): boolean {
  return (
    codePoint <= 0x1f ||
    (codePoint >= 0x7f && codePoint <= 0x9f) ||
    codePoint === 0x061c ||
    (codePoint >= 0x200b && codePoint <= 0x200f) ||
    (codePoint >= 0x2028 && codePoint <= 0x202e) ||
    (codePoint >= 0x2060 && codePoint <= 0x2069) ||
    codePoint === 0xfeff
  );
}

function cleanName(raw: unknown): string {
  if (typeof raw !== "string") return "";
  let stripped = "";
  for (const char of raw) {
    if (!isUnsafeNameChar(char.codePointAt(0) ?? 0)) stripped += char;
  }
  const trimmed = stripped.trim();
  if (!trimmed) return "";
  return Array.from(trimmed).slice(0, MAX_NAME_LENGTH).join("").trim();
}

/**
 * Checks a server URL from an announce: http or https, a local-network host,
 * and no userinfo. Returns the trimmed address and its host, or null.
 */
function parseServerUrl(raw: unknown): { url: string; host: string } | null {
  if (typeof raw !== "string") return null;
  const url = raw.trim();
  if (!url || url.length > MAX_URL_LENGTH) return null;
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  if (!parsed.hostname || !isLanHost(parsed.hostname)) return null;
  if (parsed.username || parsed.password) return null;
  const schemeEnd = url.indexOf("://");
  if (schemeEnd < 0) return null;
  const authority = url.slice(schemeEnd + 3).split(/[/?#]/, 1)[0] ?? "";
  if (!authority || authority.includes("@")) return null;
  return { url, host: parsed.host };
}

/**
 * Turns one announce from the wire (an object or a JSON string) into a server
 * suggestion, or null when it is not a valid Cadenza announce. URL validation
 * keeps a hostile announce from placing a public host, non-http URL or
 * userinfo in the address field; the display name strips control and bidi
 * override characters and is capped at 128 characters.
 */
export function parseAnnounce(raw: unknown): DiscoveredServer | null {
  let value: unknown = raw;
  if (typeof raw === "string") {
    if (raw.length > MAX_ANNOUNCE_BYTES) return null;
    try {
      value = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!isRecord(value)) return null;
  if (value.cadenza !== PROTOCOL_VERSION || value.type !== "announce") return null;
  const serverId = typeof value.server_id === "string" ? value.server_id.trim() : "";
  if (!serverId || serverId.length > MAX_SERVER_ID_LENGTH) return null;
  const target = parseServerUrl(value.url);
  if (!target) return null;
  if (value.mode !== "local" && value.mode !== "public") return null;
  const name = cleanName(value.name) || target.host;
  const version = typeof value.version === "string" ? value.version : "";
  return { serverId, name, mode: value.mode, url: target.url, version };
}
