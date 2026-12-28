// Where a server's host name points. One rule for typed addresses and for servers found on the network,
// so the two can never disagree.

/** Where a host is: this device, the local network (private, link-local or .local), Tailscale, or the internet. */
type HostPlace = "loopback" | "lan" | "tailscale" | "public";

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

function ipv4Place(octets: number[]): HostPlace {
  const [a = -1, b = -1] = octets;
  if (a === 127) return "loopback";
  if (a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254)) return "lan";
  if (a === 100 && b >= 64 && b <= 127) return "tailscale"; // CGNAT, which Tailscale uses
  return "public";
}

function ipv6Place(address: string): HostPlace {
  if (address === "::1") return "loopback";
  const mapped = /^::ffff:(?:([0-9a-f]{1,4}):([0-9a-f]{1,4})|(\d{1,3}(?:\.\d{1,3}){3}))$/.exec(address);
  if (mapped) {
    if (mapped[3]) {
      const octets = parseIpv4(mapped[3]);
      return octets ? ipv4Place(octets) : "public";
    }
    const high = parseInt(mapped[1] ?? "", 16);
    const low = parseInt(mapped[2] ?? "", 16);
    return ipv4Place([high >> 8, high & 0xff, low >> 8, low & 0xff]);
  }
  const first = address.split(":", 1)[0] ?? "";
  if (!/^[0-9a-f]{1,4}$/.test(first)) return "public";
  const prefix = parseInt(first.padStart(4, "0"), 16);
  if ((prefix & 0xfe00) === 0xfc00) return "lan"; // unique local, fc00::/7
  if ((prefix & 0xffc0) === 0xfe80) return "lan"; // link-local, fe80::/10
  return "public";
}

/** A well-formed name under .local: no empty labels. */
function isLocalName(host: string): boolean {
  if (!host.endsWith(".local")) return false;
  const label = host.slice(0, -".local".length);
  return label.length > 0 && !label.startsWith(".") && !label.endsWith(".") && !label.includes("..");
}

/** Where host (a URL's hostname, IPv6 with or without brackets) points. */
function hostPlace(hostname: string): HostPlace {
  const host = hostname.toLowerCase();
  if (host === "localhost") return "loopback";
  if (isLocalName(host)) return "lan";
  if (host.endsWith(".ts.net") && host.length > ".ts.net".length) return "tailscale";
  const ipv6 = host.startsWith("[") && host.endsWith("]") ? host.slice(1, -1) : host.includes(":") ? host : null;
  if (ipv6 !== null) return ipv6Place(ipv6);
  const octets = parseIpv4(host);
  return octets ? ipv4Place(octets) : "public";
}

/** Plain http is acceptable here: this device, the local network or Tailscale. */
export function isPrivateHost(hostname: string): boolean {
  return hostPlace(hostname) !== "public";
}

/** Always the device that asks, whatever it is called. */
export function isLoopbackHost(hostname: string): boolean {
  const host = hostname.toLowerCase();
  return hostPlace(host) === "loopback" || host.endsWith(".localhost") || host === "0.0.0.0" || host === "[::]";
}

/** A server announced on the network must be on it (or this device): never Tailscale or the internet. */
export function isLanHost(hostname: string): boolean {
  const place = hostPlace(hostname);
  return place === "lan" || place === "loopback";
}
