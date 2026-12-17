// Wire contract of the LAN discovery protocol (shared with the server's
// multicast responder). This file only validates and normalises announces:
// every announce is a hint, never a reason to connect on its own.

/** @internal Exported for its tests. The protocol version in every multicast packet. */
export const PROTOCOL_VERSION = 1;

/** @internal Exported for its tests. Largest datagram the discovery socket accepts. */
export const MAX_ANNOUNCE_BYTES = 2048;

/** @internal Exported for its tests. Longest display name accepted from an announce. */
export const MAX_NAME_LENGTH = 128;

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

function parseIpv4(host: string): number[] | null {
  const parts = host.split(".");
  if (parts.length !== 4) return null;
  const octets: number[] = [];
  for (const part of parts) {
    if (!/^[0-9]{1,3}$/.test(part)) return null;
    const value = Number(part);
    if (value > 255) return null;
    octets.push(value);
  }
  return octets;
}

function isLocalIpv4(host: string): boolean {
  const octets = parseIpv4(host);
  if (!octets) return false;
  const first = octets[0] ?? -1;
  const second = octets[1] ?? -1;
  if (first === 10) return true;
  if (first === 172 && second >= 16 && second <= 31) return true;
  if (first === 192 && second === 168) return true;
  if (first === 169 && second === 254) return true;
  return first === 127;
}

function isLocalIpv6(address: string): boolean {
  const lower = address.toLowerCase();
  if (lower === "::1") return true;
  const mapped = /^::ffff:([0-9a-f]{1,4}):([0-9a-f]{1,4})$/.exec(lower);
  if (mapped) {
    const high = parseInt(mapped[1] ?? "", 16);
    const low = parseInt(mapped[2] ?? "", 16);
    if (Number.isNaN(high) || Number.isNaN(low)) return false;
    const octets = `${high >> 8}.${high & 0xff}.${low >> 8}.${low & 0xff}`;
    return isLocalIpv4(octets);
  }
  const first = lower.split(":", 1)[0] ?? "";
  if (!/^[0-9a-f]{1,4}$/.test(first)) return false;
  const prefix = parseInt(first.padEnd(4, "0"), 16);
  if ((prefix & 0xfe00) === 0xfc00) return true;
  return (prefix & 0xffc0) === 0xfe80;
}

/**
 * True only for hosts that can be Cadenza servers on the local network:
 * private/link-local/loopback IPs or `.local` names. A public host from an
 * announce is an anti-phishing attempt and is rejected.
 */
function isLocalHostname(hostname: string): boolean {
  const host = hostname.toLowerCase();
  if (host === "localhost") return true;
  if (host.endsWith(".local")) {
    const label = host.slice(0, -".local".length);
    return label.length > 0 && !label.startsWith(".") && !label.endsWith(".") && !label.includes("..");
  }
  const ipv6 = host.startsWith("[") && host.endsWith("]") ? host.slice(1, -1) : host.includes(":") ? host : null;
  if (ipv6 !== null) return isLocalIpv6(ipv6);
  return isLocalIpv4(host);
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
  if (!url) return null;
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return null;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
  if (!parsed.hostname || !isLocalHostname(parsed.hostname)) return null;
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
  if (!serverId) return null;
  const target = parseServerUrl(value.url);
  if (!target) return null;
  if (value.mode !== "local" && value.mode !== "public") return null;
  const name = cleanName(value.name) || target.host;
  const version = typeof value.version === "string" ? value.version : "";
  return { serverId, name, mode: value.mode, url: target.url, version };
}
