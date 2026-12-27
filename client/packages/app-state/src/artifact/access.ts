import type { AccessRequest, ArtifactAccess, Grant, Machine, Session } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";

/** The access level names, by number. */
export const LEVEL_NAMES: Record<number, string> = {
  1: "Own work",
  2: "Same computer",
  3: "All agents' work",
  4: "Everything",
};

/** Who can read one artifact: the four rules the server knows. */
export type Rule = "follow" | "owner" | "machine" | "agents";

/** Names for ids the server sends: machines and agent sessions. */
export interface Names {
  machines: Machine[];
  sessions: Session[];
}

export function machineName(names: Names, id: string | undefined): string {
  if (!id) return "one CLI";
  return names.machines.find((m) => m.id === id)?.name ?? id;
}

/** "Claude Code · 3f2a": the agent and the short session id. */
export function sessionName(names: Names, id: string): string {
  const s = names.sessions.find((x) => x.id === id);
  const short = id.replace(/^s_/, "").slice(0, 4);
  return s ? `${agentLabel(s.agent)} · ${short}` : `Session ${short}`;
}

/**
 * The line under "Agent access" in menus: "Same computer (your default)", "Only you", "Agents on vm0".
 * Your own upload or canvas that follows the level reads as its library row does: agents read your own work
 * without asking only at Everything. Permissions you gave count too: "Agents on vm0 + 1 more".
 */
export function ruleLabel(
  access: Pick<ArtifactAccess, "rule" | "machine_id"> & { grants?: ArtifactAccess["grants"]; hidden?: boolean; unpublished?: boolean },
  level: number,
  names: Names,
  own = false,
): string {
  if (access.unpublished) return NO_AGENT;
  const rule = access.hidden && access.rule === "follow" ? ONLY_YOU : ruleOnly(access, level, names, own);
  const [first, ...rest] = access.grants ?? [];
  if (!first && own && rule === ONLY_YOU && access.hidden === false) return TITLE_ONLY;
  if (!first || rule === ALL_AGENTS) return rule;
  // "Only you" plus somebody is no longer only you: the first one allowed stands in for it.
  if (rule === ONLY_YOU) return grantLabel(first, names) + (rest.length ? ` + ${rest.length} more` : "");
  return `${rule} + ${rest.length + 1} more`;
}

/** What "Only you" stores: agents can't read it and don't know it exists. */
export const onlyYouAudience = { rule: "owner", hidden: true } as const;

export const TITLE_ONLY = "Agents see the title";
/** Unpublished: no agent reads it or sees its title, whatever is allowed once it is published again. */
export const NO_AGENT = "Hidden from agents";
const ONLY_YOU = "Only you";
export const ALL_AGENTS = "All my agents";

/** The sign beside who can read it, told apart by its shape: a person for only you, a person with an agent once agents are allowed. */
export interface AccessSign {
  icon: "me" | "agents";
  /** What the sign says to who can't see it, where the words beside it don't speak of agents: "Access level", "macbook". */
  name?: string;
}

/** The sign for the words of accessLabel, ruleLabel or accessLine, so that the two can't disagree. */
export function accessSign(words: string): AccessSign {
  if (words.startsWith(ONLY_YOU) || words.startsWith(NO_AGENT)) return { icon: "me" };
  return { icon: "agents", ...(!/agent/i.test(words) && { name: "Agents allowed" }) };
}

/** The words of an access line with what its sign adds, for a label that is read aloud. */
export function spokenAccess(words: string): string {
  const { name } = accessSign(words);
  return words && name ? `${words}, ${name}` : words;
}

function ruleOnly(access: Pick<ArtifactAccess, "rule" | "machine_id">, level: number, names: Names, own: boolean): string {
  switch (access.rule) {
    case "owner":
      return ONLY_YOU;
    case "machine":
      return `Agents on ${machineName(names, access.machine_id)}`;
    case "agents":
      return ALL_AGENTS;
    default:
      if (own) return level >= 4 ? ALL_AGENTS : ONLY_YOU;
      return `${LEVEL_NAMES[level] ?? "Same computer"} (your default)`;
  }
}

/** Who a grant lets read: "Agents on vm0" or "Claude Code · 3f2a". */
export function grantLabel(g: Pick<Grant, "scope" | "subject_id">, names: Names): string {
  return g.scope === "machine" ? `Agents on ${machineName(names, g.subject_id)}` : sessionName(names, g.subject_id);
}

/** A permission as giving it needs it. */
export type GrantAgain = Pick<Grant, "artifact_id" | "scope" | "subject_id"> & { can_edit?: boolean };

/** What gives a removed permission again, with editing if it had that. */
export function grantAgain(g: GrantAgain): GrantAgain {
  return { artifact_id: g.artifact_id, scope: g.scope, subject_id: g.subject_id, ...(g.can_edit ? { can_edit: true } : {}) };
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

/** What the owner can answer to an access request. */
export type Decision = "allow" | "allow-edit" | "allow-session" | "deny" | "deny-mute-session" | "deny-mute-machine";

/** The message after answering a request, e.g. "Agents on vm0 can read it". */
export function decisionMessage(decision: Decision, req: AccessRequest & { wants?: string }, names: Names): string {
  const who = sessionName(names, req.session_id);
  switch (decision) {
    case "allow":
      return `Agents on ${machineName(names, req.machine_id)} can read it`;
    case "allow-edit":
      return `${who} can edit it`;
    case "allow-session":
      return req.wants === "edit" ? `${who} can view it, not edit it` : `${who} can read it`;
    case "deny":
      return `Said no to ${who}`;
    case "deny-mute-session":
      return `Said no, and muted ${who}`;
    case "deny-mute-machine":
      return `Said no, and muted ${machineName(names, req.machine_id)}`;
  }
}
