// What a library row says it needs, and how a screen reader reads the row.
import type { AccessRequest, LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel, statusLabel, timeAgo } from "../format.ts";
import { isOriginal } from "../sharing/theirRow.ts";
import { rowLine } from "./rowkind.ts";
import { agentAtWork } from "./wording.ts";

/** The status part of a row. */
export interface RowStatus {
  text: string;
  /** True when it waits for you (shown in the accent colour, counted in Needs you). */
  needsYou: boolean;
  /** ask: a question or approval; read: an access request; done: approved; plain: nothing waits. */
  tone: "ask" | "read" | "done" | "plain";
}

export interface RowStatusOptions {
  /** Name the agent: false under a session heading, which already does. */
  showAgent: boolean;
  /** Pending access requests; those for this item make it "wants to read". */
  accessRequests?: AccessRequest[];
  /** The agent of a session, for naming who wants to read. */
  agentOfSession?: (sessionId: string) => string | undefined;
}

function sentence(agent: string | null, verb: string): string {
  if (agent) return `${agent} ${verb}`;
  return verb.charAt(0).toUpperCase() + verb.slice(1);
}

/** The row's need ("Asks a question", "Codex wants to read") or its plain status. */
export function rowStatus(item: LibraryItem, opts: RowStatusOptions): RowStatus {
  const agent = opts.showAgent ? agentLabel(item.agent) : null;
  // Who can only view somebody else's artifact answers nothing in it.
  const yours = !isOriginal(item) || item.role === "edit";
  if (yours && item.open_questions > 0) return { text: sentence(agent, "asks a question"), needsYou: true, tone: "ask" };
  if (yours && item.status === "ready" && item.needs_you) return { text: sentence(agent, "wants your OK"), needsYou: true, tone: "ask" };
  const req = opts.accessRequests?.find((r) => r.artifact_id === item.id && r.status === "open");
  if (req) {
    const who = opts.agentOfSession?.(req.session_id);
    const verb = req.wants === "edit" ? "wants to edit" : "wants to read";
    return { text: `${who ? agentLabel(who) : "An agent"} ${verb}`, needsYou: true, tone: "read" };
  }
  // "Working" on every open row says nothing; the time alone shows.
  const quiet = item.status === "active" || !agentAtWork(item);
  return { text: quiet ? "" : statusLabel(item.status), needsYou: false, tone: item.status === "approved" ? "done" : "plain" };
}

/** Reads a row as "title, what it is, status, 2 h ago", without decoration. */
export function rowAccessibleLabel(item: LibraryItem, status: RowStatus, now: number): string {
  const ago = timeAgo(item.updated_at, now);
  // "now" and dates (older than a week) read as they are.
  const when = ago === "now" || ago.includes("-") ? ago : `${ago} ago`;
  return [item.title, rowLine(item), status.text, when].filter(Boolean).join(", ");
}
