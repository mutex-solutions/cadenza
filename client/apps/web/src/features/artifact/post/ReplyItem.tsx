import { useState } from "react";
import { downloadFile } from "@cadenza/viewer";
import { timeAgo } from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";
import { describeSpot } from "./spot.ts";

const KIND: Record<string, string> = {
  note: "Note",
  comment: "Comment",
  sketch: "Sketch",
  answer: "Answer",
};

function verdictText(v?: string): string {
  return v === "approve" ? "Approved" : v === "request_changes" ? "Requested changes" : "Verdict";
}

/** A reply the owner sent, the agent's answer to it, and whether the agent has picked it up. */
export function ReplyItem({ reply: r, post, marker }: { reply: ReplyView; post?: PostView; marker?: string }) {
  const { resolveFile } = useServices();
  const [failed, setFailed] = useState(false);
  const open = async (sha: string, name: string) => {
    setFailed(false);
    try {
      downloadFile(document, await resolveFile(sha), name);
    } catch {
      setFailed(true);
    }
  };
  const labels = (r.extra as { labels?: unknown } | undefined)?.labels;
  return (
    <div className="reply" id={`reply-${r.id}`}>
      <div className="row" style={{ gap: 6 }}>
        {marker && (
          <span className="marker-label" aria-label={`Pin ${marker}`}>
            {marker}
          </span>
        )}
        <span className="reply-kind">{r.kind === "verdict" ? verdictText(r.verdict) : (KIND[r.kind] ?? r.kind)}</span>
        {r.spot && <span className="muted small">on {describeSpot(r.spot, post)}</span>}
        {r.choice && <span className="pill">{r.choice}</span>}
        <span className="spacer" />
        <span className="delivered">
          {timeAgo(r.created_at)} · {r.delivered ? "Agent has it" : "Not picked up yet"}
        </span>
      </div>
      {r.text && <div style={{ whiteSpace: "pre-wrap" }}>{r.text}</div>}
      {Array.isArray(labels) && labels.length > 0 && <div className="muted small">Labels: {labels.map(String).join(", ")}</div>}
      {r.files && r.files.length > 0 && (
        <div className="reply-files">
          {failed && <span role="alert">File unavailable. Try again later.</span>}
          {r.files.map((f) => (
            <button key={f.sha256} className="ghost small" onClick={() => void open(f.sha256, f.name)}>
              {f.name}
            </button>
          ))}
        </div>
      )}
      {r.agent_reply && (
        <div className="agent-reply">
          <span className="small">Agent replied{r.agent_reply_at ? ` · ${timeAgo(r.agent_reply_at)}` : ""}:</span>
          <div style={{ whiteSpace: "pre-wrap" }}>{r.agent_reply}</div>
        </div>
      )}
    </div>
  );
}
