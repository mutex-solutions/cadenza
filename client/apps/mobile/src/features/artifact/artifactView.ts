import { agentLabel } from "@cadenza/app-state";
import type { PostView, ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import type { HostMarker } from "../../lib/bridge";

/** Where an artifact is (plan §5.2): source (with several), machine, agent. */
export function crumbs(t: ThreadSummary, sourceName?: string): string[] {
  return [sourceName, t.machine, agentLabel(t.agent)].filter((x): x is string => !!x);
}

/** The round tabs (the mock's `.rounds`): "Round 1", "Round 2", oldest first. */
export function roundTabs(posts: readonly Pick<PostView, "id">[]): { value: string; label: string }[] {
  return posts.map((p, i) => ({ value: p.id, label: `Round ${i + 1}` }));
}

/**
 * The line under the title: what it is and which round, then when ("Canvas ·
 * version 3 · 4m ago", "round 2 of 2 · 4m ago").
 */
export function metaLine(t: ThreadSummary, posts: readonly Pick<PostView, "id">[], shownId: string | undefined, ago: string): string {
  const when = ago === "now" ? "just now" : `${ago} ago`;
  const n = posts.length;
  const at =
    Math.max(
      0,
      posts.findIndex((p) => p.id === shownId),
    ) + 1;
  if (t.kind === "canvas") return `Canvas · version ${n} · ${when}`;
  if (t.kind === "upload") return n > 1 ? `File · version ${at} of ${n} · ${when}` : `File · ${when}`;
  return n > 1 ? `round ${at} of ${n} · ${when}` : `1 round · ${when}`;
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
