import type { Machine, Mute, Session } from "@cadenza/app-transport/api";
import { agoText } from "../artifact/heading.ts";
import { agentLabel, repoName, timeAgo } from "../format.ts";

/** Pairing codes look like "KQ7-4XM"; accept them typed in any case, with or without the dash. */
export function normalizeCode(s: string): string {
  const raw = s.toUpperCase().replace(/[^A-Z0-9]/g, "");
  return raw.length === 6 ? `${raw.slice(0, 3)}-${raw.slice(3)}` : raw;
}

/** True once a typed code has all six characters. */
export function codeComplete(s: string): boolean {
  return /^[A-Z0-9]{3}-[A-Z0-9]{3}$/.test(normalizeCode(s));
}

/** The code and name from the link `cadenza login` prints (/machines?pair=KQ7-4XM&name=vm-03), if any. */
export function pairFromLink(search: string): { code: string; name: string } {
  const q = new URLSearchParams(search);
  return { code: normalizeCode(q.get("pair") ?? ""), name: (q.get("name") ?? "").trim().slice(0, 64) };
}

/**
 * A long folder path, cut to its last two parts so it fits one line ("…/cadenza/web").
 * @internal Exported for its tests.
 */
export function shortPath(p: string, max = 36): string {
  if (p.length <= max) return p;
  const parts = p.split("/").filter(Boolean);
  if (parts.length <= 2) return p;
  return `…/${parts.slice(-2).join("/")}`;
}

/** The sessions running on one machine, most recently used first. */
export function sessionsOn(machineId: string, sessions: readonly Session[]): Session[] {
  return sessions.filter((s) => s.machine_id === machineId).sort((a, b) => b.last_used_at - a.last_used_at);
}

/** The library uses the same window. */
const ONLINE_WITHIN_MS = 5 * 60_000;

/** True when the machine was seen in the last five minutes. */
export function machineOnline(m: Machine, now: number = Date.now()): boolean {
  return m.last_seen_at > 0 && now - m.last_seen_at < ONLINE_WITHIN_MS;
}

/** A machine's line in the list: "3 sessions · online", "3 sessions · offline, seen 2 h ago". */
export function machineLine(m: Machine, sessions: number, now: number = Date.now()): string {
  const count = `${sessions} ${sessions === 1 ? "session" : "sessions"}`;
  if (!m.last_seen_at) return `${count} · never seen`;
  if (machineOnline(m, now)) return `${count} · online`;
  return `${count} · offline, seen ${timeAgo(m.last_seen_at, now)} ago`;
}

/** What a session is called on screen: "Claude Code in …/shop/web". */
export function sessionLabel(s: Session): string {
  // A repo reads by its short name ("shop-web"), never its git URL; a folder by its last parts.
  const where = s.repo ? repoName(s.repo) : s.cwd ? shortPath(s.cwd) : "";
  return where ? `${agentLabel(s.agent)} in ${where}` : agentLabel(s.agent);
}

/** A session's second line: "active 5 min ago". */
export function sessionLine(s: Session, now: number = Date.now()): string {
  if (!s.last_used_at) return `started ${agoText(s.created_at, now)}`;
  const ago = timeAgo(s.last_used_at, now);
  return ago === "now" ? "active just now" : `active ${ago} ago`;
}

/** The mute for a machine or session, if its requests are muted. */
export function muteFor(scope: "machine" | "session", id: string, mutes: readonly Mute[]): Mute | undefined {
  return mutes.find((m) => m.scope === scope && m.subject_id === id);
}

/** The line under "Mute requests from …". */
export function muteLine(muted: boolean): string {
  return muted ? "Its agents can't ask you for anything." : "Its agents can ask (5 open per session, 20 per CLI).";
}

/** The one-line CLI installers, for the computer where agents work. */
export const CLI_INSTALL = {
  unix: "curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh",
  windows: "irm https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.ps1 | iex",
};

/** One way to run `cadenza login` for this source: the command and where it works. */
interface LoginCommand {
  command: string;
  where: string;
}

function isLoopbackHost(host: string): boolean {
  return host === "localhost" || host === "127.0.0.1" || host === "[::1]";
}

/**
 * The `cadenza login` lines for the source at url, with its address filled in: https is left out (the CLI adds it).
 * A source opened at localhost works only for a CLI on the same computer, so its addresses on the network come too.
 */
export function loginCommands(url: string, addresses: { kind: string; url: string }[] = []): LoginCommand[] {
  let u: URL;
  try {
    u = new URL(url);
  } catch {
    return [];
  }
  const short = (s: string) => s.replace(/^https:\/\//, "").replace(/\/+$/, "");
  if (!isLoopbackHost(u.hostname)) return [{ command: `cadenza login ${short(u.origin)}`, where: "" }];
  const out: LoginCommand[] = [{ command: `cadenza login ${u.origin}`, where: "On this computer" }];
  for (const a of addresses) {
    if (a.kind === "lan" || a.kind === "mdns" || a.kind === "vpn" || a.kind === "public") {
      out.push({ command: `cadenza login ${short(a.url)}`, where: a.kind === "vpn" ? "On your VPN" : "On another computer" });
    }
  }
  return out;
}
