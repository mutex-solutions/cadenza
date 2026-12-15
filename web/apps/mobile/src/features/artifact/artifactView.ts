import { agentLabel } from "@cadenza/app-state";
import type { ReplyView, ThreadSummary } from "@cadenza/app-transport/api";
import type { HostMarker } from "../../lib/bridge";

/** Where an artifact is (plan §5.2): source (with several), machine, agent. */
export function crumbs(t: ThreadSummary, sourceName?: string): string[] {
  return [sourceName, t.machine, agentLabel(t.agent)].filter((x): x is string => !!x);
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
