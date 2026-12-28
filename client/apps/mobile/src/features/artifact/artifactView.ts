import {
  agentLabel,
  isYours,
  olderPlace,
  pinnedReplies,
  repoName,
  rowWhat,
  versionOnScreen,
  versionTabs,
  type RowItem,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PostView, QuestionView, ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import type { HostMarker } from "../../lib/bridge";

/**
 * Where an artifact is: source, machine, agent, and the repo with the session's short id when known. received: it is
 * somebody else's, and their machine says nothing to you.
 */
export function crumbs(t: ThreadSummary, sourceName?: string, row?: RowItem, received = false): string[] {
  if (received) return [sourceName, S.member.crumb].filter((x): x is string => !!x);
  // Your own uploads, canvases and pages sit under Yours, as in the library.
  if (isYours(t)) return [sourceName, "Yours"].filter((x): x is string => !!x);
  const repo = row?.repo ? `${repoName(row.repo)}${row.session_id ? ` ${row.session_id.replace(/^s_/, "").slice(0, 4)}` : ""}` : "";
  return [sourceName, t.machine, agentLabel(t.agent), repo].filter((x): x is string => !!x);
}

type TabPost = Pick<PostView, "id"> & Partial<Pick<PostView, "title" | "summary" | "attachments">>;

/** The version tabs, oldest first: work versions numbered on their own and titled, a decision named by its question. */
export function roundTabs(
  posts: readonly TabPost[],
  questions: readonly QuestionView[] = [],
  artifactTitle?: string,
  kind?: string,
): { value: string; label: string }[] {
  return versionTabs(posts, questions, artifactTitle, kind).map((t) => ({ value: t.id, label: t.label }));
}

/** The line under the title: "Note · 4m ago", and on an older version "Note · version 1 of 3 · 2h ago". */
export function metaLine(t: ThreadSummary, posts: readonly TabPost[], shownId: string | undefined, ago: string, row?: RowItem): string {
  const when = ago === "now" ? "just now" : `${ago} ago`;
  // Decisions are not versions of the work: count only the work.
  const n = Math.max(1, versionOnScreen(posts));
  const at = Math.max(1, versionOnScreen(posts, shownId ?? posts[0]?.id));
  const what = t.kind === "canvas" ? "Note" : t.kind === "upload" ? "File" : row?.template ? rowWhat({ ...row, posts: 1 }) : "";
  return [what, olderPlace(at, n), when].filter(Boolean).join(" · ");
}

/** Replies that point at a part, as numbered markers on their posts. */
export function markersOf(replies: ReplyView[]): Record<string, HostMarker[]> {
  // The ids are the source's: none may meet a name every object has.
  const out = Object.create(null) as Record<string, HostMarker[]>;
  let n = 0;
  for (const r of pinnedReplies(replies)) {
    if (!r.post) continue;
    (out[r.post] ??= []).push({ id: r.id, spot: r.spot, label: String(++n) });
  }
  return out;
}

/** Where to scroll the round tabs so the chosen one shows; in landscape it can sit past the edge. */
export function tabScrollX(item: { x: number; width: number }, viewport: number, content: number): number {
  const centred = item.x + item.width / 2 - viewport / 2;
  return Math.max(0, Math.min(centred, Math.max(0, content - viewport)));
}
