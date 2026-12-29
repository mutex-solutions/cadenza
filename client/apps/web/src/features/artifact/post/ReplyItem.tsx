import { useContext } from "react";
import {
  attachArtifactWords,
  commentState,
  madeByPerson,
  isAnothers,
  wordsListed,
  describeSpot,
  spotOnPart,
  timeAgo,
  type CommentPlace,
} from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { replyWords } from "../mentions/replyWords.tsx";
import { WritersContext } from "../writers.ts";
import { SentFiles } from "./SentFiles.tsx";

const KIND: Record<string, string> = {
  note: "Comment",
  comment: "Comment",
  sketch: "Sketch",
  answer: "Answer",
};

function verdictText(v?: string): string {
  return v === "approve" ? "Approved" : v === "request_changes" ? "Changes requested" : "Verdict";
}

/** A reply, by name when somebody else sent it, the agent's answer to it, and whether the agent has picked it up. */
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
  const { who, yours } = useContext(WritersContext);
  const by = who(r);
  const author = by && isAnothers(by) ? by : undefined;
  const kind = r.verdict ? verdictText(r.verdict) : !listed && (Object.hasOwn(KIND, r.kind) ? KIND[r.kind] : r.kind);
  // The server keeps what an app sent beside a reply without reading it.
  const sent = (r.extra as { labels?: unknown } | undefined)?.labels;
  const labels = Array.isArray(sent) ? sent.filter((l) => typeof l === "string") : [];
  return (
    <div className="reply" id={listed ? undefined : `reply-${r.id}`}>
      <div className="reply-head">
        {marker && (
          <span className="marker-label" aria-label={`Pin ${marker}`}>
            {marker}
          </span>
        )}
        {(author || kind) && (
          <span>
            {author && <b className="reply-by">{author}</b>}
            {author && kind && " · "}
            {kind && <span className={author ? "muted" : "reply-kind"}>{kind}</span>}
          </span>
        )}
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
          {[timeAgo(r.created_at), commentState(r, !!yours && madeByPerson(post))].filter(Boolean).join(" · ")}
        </span>
      </div>
      {r.text && (
        <div className="reply-words" style={{ whiteSpace: "pre-wrap" }}>
          {replyWords(r, "text", listed ? wordsListed(r, listed) : r.text)}
        </div>
      )}
      {labels.length > 0 && <div className="muted small">Labels: {labels.join(", ")}</div>}
      <SentFiles files={r.files} />
      {!!r.artifacts?.length && <div className="muted small">{attachArtifactWords.count(r.artifacts.length)}</div>}
      {r.agent_reply && (
        <div className="agent-reply">
          <span className="small">Agent replied{r.agent_reply_at ? ` · ${timeAgo(r.agent_reply_at)}` : ""}:</span>
          <div className="reply-words" style={{ whiteSpace: "pre-wrap" }}>
            {replyWords(r, "agent_reply")}
          </div>
        </div>
      )}
    </div>
  );
}
