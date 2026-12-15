import type { ThreadSummary } from "@cadenza/app-transport/api";
import { agentLabel, timeAgo } from "../format.ts";

/** Kinds of artifacts the owner makes; everything else an agent made. */
export const OWNER_KINDS = ["canvas", "upload"] as const;

/** Anything with an artifact kind; agents' threads may have none. */
export interface Kinded {
  kind?: string;
}

/** True for your own uploads and canvases. */
export function isOwnArtifact(t: Kinded): boolean {
  return (OWNER_KINDS as readonly string[]).includes(t.kind ?? "");
}

/** One step of the path header: `vm0 › Claude Code › title`. */
export interface Crumb {
  label: string;
  /** The current artifact: shown, not a link. */
  current?: boolean;
}

/**
 * Where an artifact sits, for the header (plan §5.2): your own under "Yours",
 * an agent's under its machine and agent.
 */
export function artifactCrumbs(t: Kinded & Pick<ThreadSummary, "machine" | "agent" | "title">): Crumb[] {
  const where = isOwnArtifact(t) ? ["Yours"] : [t.machine, agentLabel(t.agent)].filter(Boolean);
  return [...where.map((label) => ({ label })), { label: t.title, current: true }];
}

/** A time as a phrase: "just now", "4 min ago", or a date when it's over a week. */
export function agoText(ms: number, now: number = Date.now()): string {
  const t = timeAgo(ms, now);
  return t === "now" ? "just now" : /^\d{4}-/.test(t) ? t : `${t} ago`;
}

/** The small line under the title: "Canvas · version 3 · edited 5 min ago", "Round 2 · 4 min ago". */
export function artifactMeta(t: Kinded & Pick<ThreadSummary, "updated_at" | "posts">, now: number = Date.now()): string {
  const when = agoText(t.updated_at, now);
  if (t.kind === "canvas") return `Canvas · version ${t.posts} · edited ${when}`;
  if (t.kind === "upload") return `Upload · ${when}`;
  return t.posts > 1 ? `Round ${t.posts} · ${when}` : when;
}
