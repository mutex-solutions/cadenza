import { useEffect, useRef } from "react";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { useKeys } from "../../app/keys.tsx";
import { inReadingPane } from "./keys.ts";
import { PostCard } from "./post/PostCard.tsx";

const noViewer = () => {};

/**
 * The artifact itself: one round (version) at a time, the latest first, with
 * Round tabs when there are several. `[` and `]` step through them.
 */
export function ArtifactBody({
  posts,
  replies,
  round,
  onRound,
  keys,
  title,
  attempt = 0,
}: {
  /** Goes up on Try again or back online: the post is drawn anew, so files that failed load again. */
  attempt?: number;
  /** The artifact's title, which the posts don't repeat. */
  title?: string;
  posts: PostView[];
  replies: ReplyView[];
  round: number;
  onRound: (i: number) => void;
  keys: boolean;
}) {
  useKeys(
    keys && posts.length > 1
      ? {
          "round-prev": (e) => {
            if (!inReadingPane(e.target) || round <= 0) return false;
            onRound(round - 1);
          },
          "round-next": (e) => {
            if (!inReadingPane(e.target) || round >= posts.length - 1) return false;
            onRound(round + 1);
          },
        }
      : {},
  );
  const post = posts[round];
  if (!post) return <p className="cz-muted">Nothing here yet.</p>;
  return (
    <div className="cz-body">
      <PostCard
        key={`${post.id}:${attempt}`}
        post={post}
        replies={replies.filter((r) => r.post === post.id && !r.question)}
        onViewer={noViewer}
        threadTitle={title}
      />
    </div>
  );
}

/**
 * The Round tabs, above the question and the body (U-22): the latest first
 * chosen. With many rounds the strip scrolls sideways and keeps the chosen
 * one in view.
 */
export function RoundTabs({ posts, round, onRound }: { posts: PostView[]; round: number; onRound: (i: number) => void }) {
  const tabs = useRef<HTMLDivElement>(null);
  useEffect(() => {
    tabs.current?.querySelector<HTMLElement>('[aria-selected="true"]')?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
  }, [round, posts.length]);
  if (posts.length < 2) return null;
  return (
    <div className="cz-rounds" role="tablist" aria-label="Rounds" ref={tabs}>
      {posts.map((p, i) => (
        <button key={p.id} type="button" role="tab" aria-selected={i === round} onClick={() => onRound(i)}>
          {p.attachments.length === 1 && p.attachments[0]?.template === "decision" ? "? Question" : `Version ${p.seq}`}
        </button>
      ))}
    </div>
  );
}
