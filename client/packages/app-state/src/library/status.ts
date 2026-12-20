// What a library row says it needs, and how a screen reader reads the row
// (plan §5.1, §5.6). Request flags name the agent only where the session
// heading doesn't already.
import type { AccessRequest, LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel, statusLabel, timeAgo } from "../format.ts";
import { agentAtWork } from "./wording.ts";

/** The status part of a row. */
export interface RowStatus {
  text: string;
  /** True when it waits for you (shown in the accent colour, counted in Needs you). */
  needsYou: boolean;
  /** ask: a question or approval; read: an access request; done: approved; plain: nothing waits. */
  tone: "ask" | "read" | "done" | "plain";
}

/** Options for rowStatus. */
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

/** rowStatus is the row's need ("Asks a question", "Codex wants to read") or its plain status. */
export function rowStatus(item: LibraryItem, opts: RowStatusOptions): RowStatus {
  const agent = opts.showAgent ? agentLabel(item.agent) : null;
  if (item.open_questions > 0) return { text: sentence(agent, "asks a question"), needsYou: true, tone: "ask" };
  if (item.status === "ready" && item.needs_you) return { text: sentence(agent, "wants your OK"), needsYou: true, tone: "ask" };
  const req = opts.accessRequests?.find((r) => r.artifact_id === item.id && r.status === "open");
  if (req) {
    const who = opts.agentOfSession?.(req.session_id);
    return { text: who ? `${agentLabel(who)} wants to read` : "An agent wants to read", needsYou: true, tone: "read" };
  }
  // Only states worth a glance: "Working" on every open row says nothing (the mock shows the time alone).
  const quiet = item.status === "active" || !agentAtWork(item);
  return { text: quiet ? "" : statusLabel(item.status), needsYou: false, tone: item.status === "approved" ? "done" : "plain" };
}

/** The file type an upload's name ends with, as the mock shows it: "CSV", "PDF". */
function fileType(title: string): string {
  const dot = title.lastIndexOf(".");
  const ext = dot > 0 ? title.slice(dot + 1) : "";
  return /^[A-Za-z0-9]{1,8}$/.test(ext) ? ext.toUpperCase() : "File";
}

/**
 * kindText is the "what it is" line under a row's title, from the artifact's
 * kind (the mock's tempo line): "CSV", "Canvas · version 3", "2 versions".
 */
export function kindText(item: LibraryItem): string {
  if (item.kind === "upload") return item.posts > 1 ? `${fileType(item.title)} · version ${item.posts}` : fileType(item.title);
  if (item.kind === "canvas") return item.unpublished || item.posts < 1 ? "Canvas · unpublished" : `Canvas · version ${item.posts}`;
  return item.posts > 1 ? `${item.posts} versions` : "1 version";
}

/** The short type label on a row's thumbnail: an upload's file type, "" for posts and canvases (drawn as text). */
export function thumbLabel(item: LibraryItem): string {
  return item.kind === "upload" ? fileType(item.title) : "";
}

/** rowAccessibleLabel reads a row as "title, what it is, status, 2 h ago", without decoration. */
export function rowAccessibleLabel(item: LibraryItem, status: RowStatus, now: number): string {
  const ago = timeAgo(item.updated_at, now);
  // "now" and dates (older than a week) read as they are.
  const when = ago === "now" || ago.includes("-") ? ago : `${ago} ago`;
  return [item.title, kindText(item), status.text, when].filter(Boolean).join(", ");
}
