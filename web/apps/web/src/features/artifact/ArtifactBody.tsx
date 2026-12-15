import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { PostCard } from "../../components/PostCard.tsx";
import { useKeys } from "./keys.ts";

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
}: {
  posts: PostView[];
  replies: ReplyView[];
  round: number;
  onRound: (i: number) => void;
  keys: boolean;
}) {
  useKeys(
    { "[": () => onRound(Math.max(0, round - 1)), "]": () => onRound(Math.min(posts.length - 1, round + 1)) },
    keys && posts.length > 1,
  );
  const post = posts[round];
  if (!post) return <p className="cz-muted">Nothing here yet.</p>;
  return (
    <div className="cz-body">
      {posts.length > 1 && (
        <div className="cz-rounds" role="tablist" aria-label="Rounds">
          {posts.map((p, i) => (
            <button key={p.id} type="button" role="tab" aria-selected={i === round} onClick={() => onRound(i)}>
              Round {p.seq}
            </button>
          ))}
        </div>
      )}
      <PostCard key={post.id} post={post} replies={replies.filter((r) => r.post === post.id && !r.question)} onViewer={noViewer} />
    </div>
  );
}
