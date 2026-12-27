import { Suspense, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { newerLine, spotsOf, withoutAskedPart } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import type { PostViewer } from "@cadenza/viewer";
import { useKeys } from "../../app/keys.tsx";
import { lazy } from "../../app/lazy.ts";
import { ArtifactBody } from "./ArtifactBody.tsx";
import { useBlockComments, type OpenPlace } from "./comments/useBlockComments.tsx";
import { inReadingPane } from "./keys.ts";
import type { Notify } from "./notify.ts";
import { QuestionBar } from "./questions/QuestionBar.tsx";
import { QuestionSpot } from "./questions/QuestionSpot.tsx";
import { useQuestions } from "./questions/useQuestions.ts";
import { RequestCards } from "./RequestCards.tsx";
import type { AccessData } from "./useArtifactAccess.ts";
import type { Pictures } from "./usePictures.tsx";
import type { useShownPost } from "./useShownPost.ts";

const QuestionsDialog = lazy(() => import("./questions/QuestionsDialog.tsx"));

/** One version with everything an agent asks about it: the bar on top, the cards above it, and questions at their part. */
export function Reading({
  view,
  shown,
  onRound,
  access,
  agent,
  notify,
  keys,
  attempt,
  pictures,
  place,
  onPlace,
  viewsOnly,
  received,
  shared,
}: {
  shared: boolean;
  received: boolean;
  /** You can only view it: nothing here is yours to answer. */
  viewsOnly: boolean;
  view: ThreadView;
  shown: ReturnType<typeof useShownPost>;
  /** A version tab was pressed. */
  onRound: (at: number) => void;
  access: AccessData;
  agent: string;
  notify: Notify;
  /** Off while a dialog of the page is open. */
  keys: boolean;
  attempt: number;
  pictures: Pictures;
  /** The part or heading whose comments are open. */
  place: OpenPlace | null;
  onPlace: (place: OpenPlace | null) => void;
}) {
  const { round, pick, newer, showNewer } = shown;
  const post = view.posts[round];
  const [drawn, setDrawn] = useState<{ postId: string; viewer: PostViewer; page?: string }>();
  const viewer = drawn && drawn.postId === post?.id ? drawn.viewer : null;
  const questions = useQuestions({ view, postId: post?.id, viewer, page: viewer ? drawn?.page : undefined, agent, notify });
  const comments = useBlockComments({ view, post, viewer, place, onPlace, access, agent, notify, viewsOnly, shared });
  const [listed, setListed] = useState(false);
  const spots = useMemo(() => spotsOf(questions.asked), [questions.asked]);
  const drawnPosts = useMemo(() => view.posts.map((p) => withoutAskedPart(p, view.questions, view.replies)), [view]);
  const go = (dir: 1 | -1) => (e: KeyboardEvent) => inReadingPane(e.target) && questions.step(dir);
  useKeys(keys && !listed && !viewsOnly ? { "question-next": go(1), "question-prev": go(-1) } : {});
  const spot = {
    questions,
    agent,
    access,
    posts: view.posts,
    notify,
    onList: () => setListed(true),
    received,
    title: view.thread.title,
    viewsOnly,
  };
  return (
    <>
      <div className="cz-qtop">
        {newer && (
          <p className="cz-newer" role="status">
            {newerLine(view.posts, newer)}
            {" · "}
            <button type="button" className="cz-link" onClick={showNewer}>
              Show
            </button>
          </p>
        )}
        {!viewsOnly && <QuestionBar key={post?.id} questions={questions} onList={() => setListed(true)} />}
      </div>
      <RequestCards
        view={view}
        postId={post?.id}
        onShowPost={pick}
        access={access}
        agent={agent}
        notify={notify}
        questions={questions}
        received={received}
        viewsOnly={viewsOnly}
        top={spots
          .filter((s) => !s.at)
          .map((s) => (
            <QuestionSpot key={s.key} spot={s} {...spot} />
          ))}
      />
      <ArtifactBody
        staticBlocks={!!view.origin}
        title={view.thread.title}
        posts={drawnPosts}
        replies={view.replies}
        round={round}
        onRound={onRound}
        keys={keys && !listed}
        attempt={attempt}
        pictures={pictures}
        comments={comments.buttons}
        onViewer={(postId, v, page) => setDrawn(v ? { postId, viewer: v, page } : undefined)}
      />
      {viewer &&
        spots.map((s) => {
          const place = s.at && viewer.placeAfter(s.at.attachment, s.at.block, s.at.page);
          return place && createPortal(<QuestionSpot spot={s} {...spot} />, place, s.key);
        })}
      {comments.dialog}
      {listed && (
        <Suspense fallback={null}>
          <QuestionsDialog questions={questions} posts={view.posts} postId={post?.id} onClose={() => setListed(false)} />
        </Suspense>
      )}
    </>
  );
}
