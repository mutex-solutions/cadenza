import type { AccessRequest, ArtifactAccess, Grant, Machine, Session } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";

/** The access level names (R6), by number. */
export const LEVEL_NAMES: Record<number, string> = {
  1: "Own work",
  2: "Same machine",
  3: "All agents' work",
  4: "Everything",
};

/** Who can read one artifact: the four rules the server knows (R15, R17). */
export type Rule = "follow" | "owner" | "machine" | "agents";

/** Names for ids the server sends: machines and agent sessions. */
export interface Names {
  machines: Machine[];
  sessions: Session[];
}

export function machineName(names: Names, id: string | undefined): string {
  if (!id) return "one machine";
  return names.machines.find((m) => m.id === id)?.name ?? id;
}

/** "Claude Code · 3f2a": the agent and the short session id. */
export function sessionName(names: Names, id: string): string {
  const s = names.sessions.find((x) => x.id === id);
  const short = id.replace(/^s_/, "").slice(0, 4);
  return s ? `${agentLabel(s.agent)} · ${short}` : `Session ${short}`;
}

/** The line under "Who can read this" in menus: "Follow the level: Same machine", "Only you", "Agents on vm0". */
export function ruleLabel(access: Pick<ArtifactAccess, "rule" | "machine_id">, level: number, names: Names): string {
  switch (access.rule) {
    case "owner":
      return "Only you";
    case "machine":
      return `Agents on ${machineName(names, access.machine_id)}`;
    case "agents":
      return "All my agents";
    default:
      return `Follow the level: ${LEVEL_NAMES[level] ?? "Same machine"}`;
  }
}

/** Who a grant lets read: "Agents on vm0" or "Claude Code · 3f2a". */
export function grantLabel(g: Pick<Grant, "scope" | "subject_id">, names: Names): string {
  return g.scope === "machine" ? `Agents on ${machineName(names, g.subject_id)}` : sessionName(names, g.subject_id);
}

/** Open requests to read one artifact, oldest first, leaving out expired ones. */
export function openRequestsFor(requests: AccessRequest[], artifactId: string, now: number = Date.now()): AccessRequest[] {
  return requests
    .filter((r) => r.artifact_id === artifactId && r.status === "open" && r.expires_at > now)
    .sort((a, b) => a.created_at - b.created_at);
}

/** "expires in 23 h" / "expires in 12 min". */
export function expiresIn(expiresAt: number, now: number = Date.now()): string {
  const min = Math.max(1, Math.round((expiresAt - now) / 60_000));
  return min < 60 ? `expires in ${min} min` : `expires in ${Math.round(min / 60)} h`;
}

/** What the owner can answer to an access request (R12). */
export type Decision = "allow" | "allow-session" | "deny" | "deny-mute-session" | "deny-mute-machine";

/** The message after answering a request, e.g. "Agents on vm0 can read this". */
export function decisionMessage(decision: Decision, req: AccessRequest, names: Names): string {
  const who = sessionName(names, req.session_id);
  switch (decision) {
    case "allow":
      return `Agents on ${machineName(names, req.machine_id)} can read this`;
    case "allow-session":
      return `${who} can read this`;
    case "deny":
      return `You said no to ${who}`;
    case "deny-mute-session":
      return `You said no to ${who}, and muted it`;
    case "deny-mute-machine":
      return `You said no, and muted ${machineName(names, req.machine_id)}`;
  }
}
