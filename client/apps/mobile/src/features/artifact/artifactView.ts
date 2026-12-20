import { agentLabel, isOwnArtifact, repoName, rowWhat, type RowItem } from "@cadenza/app-state";
import type { PostView, ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import type { HostMarker } from "../../lib/bridge";

/**
 * Where an artifact is (the mock's `.crumb`): source, machine, agent, and the
 * repo with the session's short id when the library row says them.
 */
export function crumbs(t: ThreadSummary, sourceName?: string, row?: RowItem): string[] {
  // Your own uploads and canvases sit under Yours, as in the library.
  if (isOwnArtifact(t)) return [sourceName, "Yours"].filter((x): x is string => !!x);
  const repo = row?.repo ? `${repoName(row.repo)}${row.session_id ? ` ${row.session_id.replace(/^s_/, "").slice(0, 4)}` : ""}` : "";
  return [sourceName, t.machine, agentLabel(t.agent), repo].filter((x): x is string => !!x);
}

/** The version tabs (the mock's `.rounds`): "Version 1", "Version 2", oldest first. */
export function roundTabs(
  posts: readonly (Pick<PostView, "id"> & Partial<Pick<PostView, "attachments">>)[],
): { value: string; label: string }[] {
  // A decision version is a question of its own: marked "?" instead of a number (round 1 #15).
  return posts.map((p, i) => ({
    value: p.id,
    label: p.attachments?.length === 1 && p.attachments[0]?.template === "decision" ? "? Question" : `Version ${i + 1}`,
  }));
}

/**
 * The line under the title: what it is and which version, then when ("Canvas ·
 * version 3 · 4m ago", "version 2 of 2 · 4m ago").
 */
export function metaLine(
  t: ThreadSummary,
  posts: readonly (Pick<PostView, "id"> & Partial<Pick<PostView, "attachments">>)[],
  shownId: string | undefined,
  ago: string,
  row?: RowItem,
): string {
  const when = ago === "now" ? "just now" : `${ago} ago`;
  const n = posts.length;
  const at =
    Math.max(
      0,
      posts.findIndex((p) => p.id === shownId),
    ) + 1;
  if (t.kind === "canvas") return `Canvas · version ${n} · ${when}`;
  if (t.kind === "upload") return n > 1 ? `File · version ${at} of ${n} · ${when}` : `File · ${when}`;
  // What it is from the row's template ("Before & after"), as the mock's tempo line.
  const what = row?.template ? `${rowWhat({ ...row, posts: 1 })} · ` : "";
  return n > 1 ? `${what}version ${at} of ${n} · ${when}` : `${what}1 version · ${when}`;
}

/** Pinned comments as numbered markers on the posts they point at. */
export function markersOf(replies: ReplyView[]): Record<string, HostMarker[]> {
  const out: Record<string, HostMarker[]> = {};
  let n = 0;
  for (const r of replies) {
    if (r.kind !== "comment" || !r.spot || !r.post) continue;
    (out[r.post] ??= []).push({ id: r.id, spot: r.spot, label: String(++n) });
  }
  return out;
}

/**
 * Where to scroll the round tabs so the chosen one shows, centred when it
 * can be: in landscape round 10 can sit past the edge (QA F14).
 */
export function tabScrollX(item: { x: number; width: number }, viewport: number, content: number): number {
  const centred = item.x + item.width / 2 - viewport / 2;
  return Math.max(0, Math.min(centred, Math.max(0, content - viewport)));
}
