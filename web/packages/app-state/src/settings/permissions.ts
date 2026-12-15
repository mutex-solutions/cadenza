import type { AccessRequest, Grant, Machine, Mute, Session } from "@cadenza/app-transport/api";
import { sessionLabel } from "./machines.ts";

/**
 * Who a grant, mute or request is for, by name: "Agents on vm0" or "Claude Code in …/shop".
 * @internal Exported for its tests.
 */
export function subjectName(scope: string, id: string, machines: readonly Machine[], sessions: readonly Session[]): string {
  if (scope === "machine") {
    const m = machines.find((x) => x.id === id);
    return m ? `Agents on ${m.name}` : "A removed machine";
  }
  const s = sessions.find((x) => x.id === id);
  return s ? sessionLabel(s) : "An ended session";
}

/** One row in "All permissions": an artifact readable through a grant. */
interface PermissionRow {
  grant: Grant;
  title: string;
  /** "Allowed once" for a request you allowed, "Given by you" otherwise. */
  how: string;
}

/** Permissions grouped by who they are for, in the order first seen. */
export interface PermissionGroup {
  who: string;
  rows: PermissionRow[];
}

/** PermissionNames to show: artifact titles by id, plus the machines and sessions grants name. */
export interface PermissionNames {
  titles: ReadonlyMap<string, string>;
  machines: readonly Machine[];
  sessions: readonly Session[];
}

/** A title for an artifact id, or a neutral stand-in when the library didn't return it. */
function titleOf(id: string, titles: ReadonlyMap<string, string>): string {
  return titles.get(id) || "Untitled artifact";
}

/** Groups grants by machine or session for the review list (R80), newest first inside each. */
export function groupGrants(grants: readonly Grant[], names: PermissionNames): PermissionGroup[] {
  const groups = new Map<string, PermissionGroup>();
  const sorted = [...grants].sort((a, b) => b.created_at - a.created_at);
  for (const g of sorted) {
    const who = subjectName(g.scope, g.subject_id, names.machines, names.sessions);
    let group = groups.get(who);
    if (!group) {
      group = { who, rows: [] };
      groups.set(who, group);
    }
    group.rows.push({
      grant: g,
      title: titleOf(g.artifact_id, names.titles),
      how: g.origin === "request" ? "Allowed once" : "Given by you",
    });
  }
  return [...groups.values()];
}

/** The number of distinct artifacts readable through grants: what narrowing the level keeps (R69). */
export function grantedArtifacts(grants: readonly Grant[]): number {
  return new Set(grants.map((g) => g.artifact_id)).size;
}

/** The message after removing a grant. */
export function grantRemovedMessage(title: string): string {
  return `Removed. “${title}” follows the level again`;
}

/** The line describing a waiting access request: "Agents on vm0 want to read “Plan”". */
export function requestLine(r: AccessRequest, names: PermissionNames): string {
  const who = subjectName("session", r.session_id, names.machines, names.sessions);
  return `${who} wants to read “${titleOf(r.artifact_id, names.titles)}”`;
}

/** A mute's line in the list: who it silences. */
export function muteName(m: Mute, names: PermissionNames): string {
  const who = subjectName(m.scope, m.subject_id, names.machines, names.sessions);
  return m.scope === "machine" ? who.replace(/^Agents on /, "") : who;
}
