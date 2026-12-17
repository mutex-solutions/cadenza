import { isPrivateHost } from "./hosts.ts";

/** The result of checking a server address typed by the owner. */
export type ServerUrlCheck = { ok: true; url: string; warning?: string } | { ok: false; error: string };

/**
 * Checks and normalizes a server address: https, or http on a private network
 * with a warning. A bare address gets a scheme: http:// for a private or LAN
 * host (192.168.1.20:8080), where servers rarely have a certificate, and
 * https:// for anything else (cadenza.example.com).
 */
export function checkServerUrl(input: string): ServerUrlCheck {
  let s = input.trim();
  if (!s) return { ok: false, error: "Enter your Cadenza server address." };
  if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(s)) s = `${bareIsPrivate(s) ? "http" : "https"}://${s}`;
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return { ok: false, error: "That doesn't look like a web address." };
  }
  if (u.protocol !== "https:" && u.protocol !== "http:") return { ok: false, error: "Use an https:// address." };
  if (!u.hostname) return { ok: false, error: "That doesn't look like a web address." };
  const url = `${u.protocol}//${u.host}${u.pathname.replace(/\/+$/, "")}`;
  if (u.protocol === "http:") {
    if (!isPrivateHost(u.hostname)) {
      return { ok: false, error: "Use https:// for servers on the internet. Plain http:// only works on your own network." };
    }
    return { ok: true, url, warning: "This connection isn't encrypted. That's fine on your own network or Tailscale." };
  }
  return { ok: true, url };
}

/** Whether an address typed without a scheme names a private or LAN host. */
function bareIsPrivate(bare: string): boolean {
  try {
    return isPrivateHost(new URL(`http://${bare}`).hostname);
  } catch {
    return false;
  }
}
