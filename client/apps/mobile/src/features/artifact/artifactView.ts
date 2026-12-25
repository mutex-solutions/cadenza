import {
  agentLabel,
  isOwnArtifact,
  madeByAgent,
  pinnedReplies,
  repoName,
  rowWhat,
  versionOnScreen,
  versionTabs,
  type RowItem,
} from "@cadenza/app-state";
import type { PostView, QuestionView, ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import type { HostMarker } from "../../lib/bridge";

/** Where an artifact is: source, machine, agent, and the repo with the session's short id when known. */
export function crumbs(t: ThreadSummary, sourceName?: string, row?: RowItem): string[] {
  // Your own uploads and canvases sit under Yours, as in the library.
  if (isOwnArtifact(t)) return [sourceName, "Yours"].filter((x): x is string => !!x);
  const repo = row?.repo ? `${repoName(row.repo)}${row.session_id ? ` ${row.session_id.replace(/^s_/, "").slice(0, 4)}` : ""}` : "";
  return [sourceName, t.machine, agentLabel(t.agent), repo].filter((x): x is string => !!x);
}

/** Whether anybody reads what you write about a version: on your own work, only an agent's version has somebody. */
export function hasReader(t: ThreadSummary, post: PostView | undefined): boolean {
  return !isOwnArtifact(t) || madeByAgent(post);
}

type TabPost = Pick<PostView, "id"> & Partial<Pick<PostView, "title" | "summary" | "attachments">>;

/** The version tabs, oldest first: work versions numbered on their own and titled, a decision named by its question. */
export function roundTabs(
  posts: readonly TabPost[],
  questions: readonly QuestionView[] = [],
  artifactTitle?: string,
): { value: string; label: string }[] {
  return versionTabs(posts, questions, artifactTitle).map((t) => ({ value: t.id, label: t.label }));
}

/** The line under the title: "Canvas · version 3 · 4m ago", "Canvas · version 1 of 3 · 2h ago", "version 2 of 2 · 4m ago". */
export function metaLine(t: ThreadSummary, posts: readonly TabPost[], shownId: string | undefined, ago: string, row?: RowItem): string {
  const when = ago === "now" ? "just now" : `${ago} ago`;
  // Decisions are not versions of the work: count only the work.
  const n = Math.max(1, versionOnScreen(posts));
  const at = Math.max(1, versionOnScreen(posts, shownId ?? posts[0]?.id));
  if (t.kind === "canvas") return `Canvas · version ${at === n ? n : `${at} of ${n}`} · ${when}`;
  if (t.kind === "upload") return n > 1 ? `File · version ${at} of ${n} · ${when}` : `File · ${when}`;
  const what = row?.template ? `${rowWhat({ ...row, posts: 1 })} · ` : "";
  return n > 1 ? `${what}version ${at} of ${n} · ${when}` : `${what}1 version · ${when}`;
}

/** Replies that point at a part, as numbered markers on their posts. */
export function markersOf(replies: ReplyView[]): Record<string, HostMarker[]> {
  const out: Record<string, HostMarker[]> = {};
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
