import { useState } from "react";
import { commentPart, commentWords, dropComment, questionWords, sendsLine, tooMuchLine, type QueuedComment } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useAnswers } from "../cards/answers.ts";
import { CommentDialog } from "./CommentDialog.tsx";
import type { Questions } from "./useQuestions.ts";
import { WaitingRow } from "./WaitingRow.tsx";

/** The comments that wait on a version: each with the part it is about, Change and Take out. named says what they are, among answers. */
export function CommentRows({ comments, post, named = false }: { comments: readonly QueuedComment[]; post: PostView; named?: boolean }) {
  const answers = useAnswers();
  const [changing, setChanging] = useState<QueuedComment>();
  return (
    <>
      <ul className="cz-waiting">
        {comments.map((c) => {
          const part = commentPart(c, post);
          return (
            <WaitingRow
              key={c.id}
              about={commentWords(c)}
              onChange={() => setChanging(c)}
              onTakeOut={() => dropComment(answers, post.id, c.id)}
            >
              {named && <small className="cz-muted">{questionWords.comment} </small>}
              {part && <b>{part}: </b>}
              {commentWords(c)}
            </WaitingRow>
          );
        })}
      </ul>
      {changing && <CommentDialog post={post} comment={changing} onClose={() => setChanging(undefined)} />}
    </>
  );
}

/** In a review: the comments you collected, and what your decision will take along. */
export function ReviewComments({ questions, post }: { questions: Questions; post: PostView }) {
  const [adding, setAdding] = useState(false);
  const { comments, bar, canQueue } = questions;
  const answers = bar.waiting - comments.length;
  const sends = canQueue && (tooMuchLine(answers, comments.length) || sendsLine(answers, comments.length));
  if (!canQueue && comments.length === 0) return null;
  return (
    <div className="cz-review-comments">
      {comments.length > 0 && <CommentRows comments={comments} post={post} />}
      {canQueue && (
        <button type="button" className="cz-link" onClick={() => setAdding(true)}>
          {questionWords.addComment}
        </button>
      )}
      {sends && <p className="cz-hint">{sends}</p>}
      {adding && <CommentDialog post={post} onClose={() => setAdding(false)} />}
    </div>
  );
}
