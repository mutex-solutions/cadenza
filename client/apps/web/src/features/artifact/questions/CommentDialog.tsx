import { useState } from "react";
import { commentsOf, keepComment, postParts, questionWords, wordsKey, type QueuedComment } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useAnswers } from "../cards/answers.ts";
import { WriteDialog } from "../WriteDialog.tsx";

/** Writes a comment that waits in the queue, or changes one that does. */
export function CommentDialog({ post, comment, onClose }: { post: PostView; comment?: QueuedComment; onClose: () => void }) {
  const answers = useAnswers();
  const [keepAs] = useState(() => {
    if (!comment) return wordsKey.comment(post.id);
    const key = wordsKey.edit(comment.id);
    // Something half changed the last time is there again.
    if (!answers.read(key).text) answers.keep(key, { text: comment.text, part: comment.part });
    return key;
  });
  const close = () => {
    const kept = answers.read(keepAs);
    if (comment && kept.text === comment.text && kept.part === comment.part) answers.keep(keepAs, {});
    onClose();
  };
  return (
    <WriteDialog
      keepAs={keepAs}
      title={questionWords.addComment}
      placeholder="What should change?"
      hint="It waits with your other answers until you send them."
      action={questionWords.addToQueue}
      parts={postParts(post)}
      onClose={close}
      onSend={async (text, part) => {
        // Sent or taken out in another tab meanwhile: it goes back in as a new one.
        const known = comment && commentsOf(answers.read, post.id).some((c) => c.id === comment.id);
        keepComment(answers, post.id, { ...(known ? { id: comment.id } : {}), text, part: part?.key });
        onClose();
      }}
    />
  );
}
