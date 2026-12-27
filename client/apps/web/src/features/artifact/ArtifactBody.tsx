import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { pinnedReplies, versionTabs } from "@cadenza/app-state";
import type { PostView, QuestionView, ReplyView } from "@cadenza/app-transport/api";
import type { CommentsHost, PostViewer } from "@cadenza/viewer";
import { S } from "@cadenza/strings";
import { useKeys } from "../../app/keys.tsx";
import { inReadingPane } from "./keys.ts";
import { PostCard } from "./post/PostCard.tsx";
import type { Pictures } from "./usePictures.tsx";

/** The artifact, one version at a time, latest first; h and l step through the versions and say which one shows. */
export function ArtifactBody({
  posts,
  replies,
  round,
  onRound,
  keys,
  title,
  attempt = 0,
  comments,
  onViewer,
  pictures,
  staticBlocks,
}: {
  staticBlocks?: boolean;
  /** Goes up on Try again or back online: the post is drawn anew, so files that failed load again. */
  attempt?: number;
  /** The comment button of each part; none where nobody would get a comment. */
  comments?: CommentsHost;
  /** The artifact's title, which the posts don't repeat. */
  title?: string;
  posts: PostView[];
  replies: ReplyView[];
  round: number;
  onRound: (i: number) => void;
  keys: boolean;
  /** The drawn version, and null when it goes: questions show at its parts. */
  onViewer: (postId: string, viewer: PostViewer | null, page?: string) => void;
  pictures: Pictures;
}) {
  const [said, setSaid] = useState("");
  const step = (d: number) => (e: globalThis.KeyboardEvent) => {
    const to = round + d;
    if (!inReadingPane(e.target) || to < 0 || to >= posts.length) return false;
    onRound(to);
    setSaid(S.keys.version(to + 1, posts.length));
  };
  useKeys(keys && posts.length > 1 ? { "round-prev": step(-1), "round-next": step(1) } : {});
  const post = posts[round];
  if (!post) return <p className="cz-muted">Nothing here yet.</p>;
  // An answer has its card above; one that names a part of the document also shows here, with its pin.
  const pinned = new Set(pinnedReplies(replies).map((r) => r.id));
  return (
    <div className="cz-body">
      <p className="sr-only" role="status">
        {said}
      </p>
      <PostCard
        staticBlocks={staticBlocks}
        key={`${post.id}:${attempt}`}
        post={post}
        latest={round === posts.length - 1}
        replies={replies.filter((r) => r.post === post.id && (!r.question || pinned.has(r.id)))}
        comments={comments}
        onViewer={onViewer}
        threadTitle={title}
        pictures={pictures}
      />
    </div>
  );
}

/**
 * The version tabs, latest first; with many versions the strip scrolls and keeps the chosen one in view. Tab reaches
 * the chosen one; ← → (home, end) choose another.
 */
export function RoundTabs({
  posts,
  questions,
  kind,
  title,
  round,
  onRound,
}: {
  posts: PostView[];
  questions?: QuestionView[];
  kind?: string;
  /** The artifact's title: a version titled the same shows only its number. */
  title?: string;
  round: number;
  onRound: (i: number) => void;
}) {
  const tabs = useRef<HTMLDivElement>(null);
  useEffect(() => {
    // Only the strip scrolls: scrollIntoView would also move the page under a reader further down.
    const strip = tabs.current;
    const tab = strip?.querySelector<HTMLElement>('[aria-selected="true"]');
    if (!strip || !tab) return;
    const show = () => {
      const left = tab.offsetLeft - strip.offsetLeft;
      if (left < strip.scrollLeft) strip.scrollLeft = left;
      else if (left + tab.offsetWidth > strip.scrollLeft + strip.clientWidth) strip.scrollLeft = left + tab.offsetWidth - strip.clientWidth;
    };
    show();
    // The tabs grow when their font arrives, and one that grows moves those after it.
    if (typeof ResizeObserver !== "function") return;
    const grown = new ResizeObserver(show);
    for (const t of strip.children) grown.observe(t);
    return () => grown.disconnect();
  }, [round, posts.length]);
  if (posts.length < 2) return null;
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const last = posts.length - 1;
    const to = { ArrowLeft: round - 1, ArrowRight: round + 1, Home: 0, End: last }[e.key];
    if (to === undefined || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault();
    const next = Math.max(0, Math.min(last, to));
    onRound(next);
    tabs.current?.querySelectorAll<HTMLElement>("[role=tab]")[next]?.focus();
  };
  return (
    // eslint-disable-next-line jsx-a11y/interactive-supports-focus -- its tabs take focus, one at a time
    <div className="cz-rounds" data-kind={kind} role="tablist" aria-label="Versions" ref={tabs} onKeyDown={onKey}>
      {versionTabs(posts, questions, title, kind).map((t, i) => (
        <button key={t.id} type="button" role="tab" aria-selected={i === round} tabIndex={i === round ? 0 : -1} onClick={() => onRound(i)}>
          {t.label}
        </button>
      ))}
    </div>
  );
}
