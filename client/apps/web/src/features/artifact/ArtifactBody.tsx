import { useEffect, useRef } from "react";
import { versionTabs, workVersion } from "@cadenza/app-state";
import type { PostView, QuestionView, ReplyView } from "@cadenza/app-transport/api";
import { useKeys } from "../../app/keys.tsx";
import { inReadingPane } from "./keys.ts";
import { PostCard } from "./post/PostCard.tsx";

const noViewer = () => {};

/** The artifact, one version at a time, latest first; `[` and `]` step through the versions. */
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
        version={workVersion(posts, post.id)}
        replies={replies.filter((r) => r.post === post.id && !r.question)}
        onViewer={noViewer}
        threadTitle={title}
      />
    </div>
  );
}

/** The version tabs, latest first; with many versions the strip scrolls and keeps the chosen one in view. */
export function RoundTabs({
  posts,
  questions,
  title,
  round,
  onRound,
}: {
  posts: PostView[];
  questions?: QuestionView[];
  /** The artifact's title: a version titled the same shows only its number. */
  title?: string;
  round: number;
  onRound: (i: number) => void;
}) {
  const tabs = useRef<HTMLDivElement>(null);
  useEffect(() => {
    tabs.current?.querySelector<HTMLElement>('[aria-selected="true"]')?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
  }, [round, posts.length]);
  if (posts.length < 2) return null;
  return (
    <div className="cz-rounds" role="tablist" aria-label="Versions" ref={tabs}>
      {versionTabs(posts, questions, title).map((t, i) => (
        <button key={t.id} type="button" role="tab" aria-selected={i === round} onClick={() => onRound(i)}>
          {t.label}
        </button>
      ))}
    </div>
  );
}
