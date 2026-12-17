import { describe, expect, it } from "vitest";
import { isLanHost, isPrivateHost } from "./hosts.ts";

// [host, private (http allowed), lan (believed from a network announce)]
const CASES: [string, boolean, boolean][] = [
  // loopback
  ["localhost", true, true],
  ["127.0.0.1", true, true],
  ["127.255.0.9", true, true],
  ["::1", true, true],
  ["[::1]", true, true],
  // private IPv4 and its edges
  ["10.0.0.2", true, true],
  ["172.16.0.1", true, true],
  ["172.31.255.255", true, true],
  ["172.15.0.1", false, false],
  ["172.32.0.1", false, false],
  ["192.168.1.20", true, true],
  ["192.169.1.20", false, false],
  // IPv4 link-local
  ["169.254.10.20", true, true],
  ["169.255.0.1", false, false],
  // IPv6 unique local (fc00::/7) and link-local (fe80::/10)
  ["fd12:3456::5", true, true],
  ["[fc00::1]", true, true],
  ["fe80::1", true, true],
  ["[febf::1]", true, true],
  ["fec0::1", false, false],
  ["fd::1", false, false],
  ["2001:db8::1", false, false],
  // IPv4-mapped IPv6
  ["::ffff:192.168.1.5", true, true],
  ["::ffff:c0a8:105", true, true],
  ["::ffff:8.8.8.8", false, false],
  // names
  ["printer.local", true, true],
  [".local", false, false],
  ["a..local", false, false],
  ["box.tail1234.ts.net", true, false],
  // Tailscale CGNAT is private, but never on this network
  ["100.64.0.1", true, false],
  ["100.127.255.1", true, false],
  ["100.63.0.1", false, false],
  // public lookalikes
  ["8.8.8.8", false, false],
  ["192.168.1.20.example.com", false, false],
  ["local.example.com", false, false],
  ["localhost.example.com", false, false],
  ["10.0.0.256", false, false],
  ["cadenza.example.com", false, false],
];

describe("host places", () => {
  it.each(CASES)("%s: private %s, on this network %s", (host, priv, lan) => {
    expect(isPrivateHost(host)).toBe(priv);
    expect(isLanHost(host)).toBe(lan);
  });
});
