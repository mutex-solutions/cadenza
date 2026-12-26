import { wordsListed, describeSpot, notPickedUp, spotOnPart, timeAgo, type CommentPlace } from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { SentFiles } from "./SentFiles.tsx";

const KIND: Record<string, string> = {
  note: "Comment",
  comment: "Comment",
  sketch: "Sketch",
  answer: "Answer",
};

function verdictText(v?: string): string {
  return v === "approve" ? "Approved" : v === "request_changes" ? "Requested changes" : "Verdict";
}

/** A reply the owner sent, the agent's answer to it, and whether the agent has picked it up. */
export function ReplyItem({
  reply: r,
  post,
  marker,
  onShow,
  listed,
}: {
  reply: ReplyView;
  post?: PostView;
  marker?: string;
  /** Shows the part the reply points at, on whichever page it is. */
  onShow?: () => void;
  /**
   * Shown a second time, over the page that has it, among the comments on this place: neither its kind nor the place is
   * said again, and a pin on the page leads to the one there.
   */
  listed?: CommentPlace;
}) {
  const labels = (r.extra as { labels?: unknown } | undefined)?.labels;
  return (
    <div className="reply" id={listed ? undefined : `reply-${r.id}`}>
      <div className="reply-head">
        {marker && (
          <span className="marker-label" aria-label={`Pin ${marker}`}>
            {marker}
          </span>
        )}
        {(!listed || r.verdict) && <span className="reply-kind">{r.verdict ? verdictText(r.verdict) : (KIND[r.kind] ?? r.kind)}</span>}
        {listed && r.spot && spotOnPart(r.spot) && <span className="muted small">on {spotOnPart(r.spot)}</span>}
        {!listed &&
          r.spot &&
          (onShow ? (
            <button type="button" className="cz-link small" onClick={onShow}>
              on {describeSpot(r.spot, post)}
            </button>
          ) : (
            <span className="muted small">on {describeSpot(r.spot, post)}</span>
          ))}
        {r.choice && <span className="pill">{r.choice}</span>}
        {!listed && <span className="spacer" />}
        <span className="delivered">
          {timeAgo(r.created_at)} · {r.delivered ? "Agent has it" : notPickedUp(r)}
        </span>
      </div>
      {r.text && <div style={{ whiteSpace: "pre-wrap" }}>{listed ? wordsListed(r, listed) : r.text}</div>}
      {Array.isArray(labels) && labels.length > 0 && <div className="muted small">Labels: {labels.map(String).join(", ")}</div>}
      <SentFiles files={r.files} />
      {r.agent_reply && (
        <div className="agent-reply">
          <span className="small">Agent replied{r.agent_reply_at ? ` · ${timeAgo(r.agent_reply_at)}` : ""}:</span>
          <div style={{ whiteSpace: "pre-wrap" }}>{r.agent_reply}</div>
        </div>
      )}
    </div>
  );
}
