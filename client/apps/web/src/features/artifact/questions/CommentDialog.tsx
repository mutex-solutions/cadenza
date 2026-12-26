import { useState } from "react";
import {
  commentsOf,
  fileIds,
  filesMayWait,
  keepComment,
  keptOf,
  postParts,
  questionWords,
  queuedOf,
  wordsKey,
  written,
  type QueuedComment,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";
import { useAnswers } from "../cards/answers.ts";
import { WriteDialog } from "../WriteDialog.tsx";

/** Writes a comment that waits in the queue, or changes one that does. */
export function CommentDialog({ post, comment, onClose }: { post: PostView; comment?: QueuedComment; onClose: () => void }) {
  const { client } = useServices();
  const answers = useAnswers();
  const [keepAs] = useState(() => {
    if (!comment) return wordsKey.comment(post.id);
    const key = wordsKey.edit(comment.id);
    // Something half changed the last time is there again.
    if (!written(answers.read(key))) answers.keep(key, { text: comment.text, part: comment.part, files: keptOf(comment.files) });
    return key;
  });
  const close = () => {
    const kept = answers.read(keepAs);
    if (
      comment &&
      (kept.text ?? "") === comment.text &&
      kept.part === comment.part &&
      fileIds(kept) === fileIds({ files: keptOf(comment.files) })
    )
      answers.keep(keepAs, {});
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
      waits
      onSend={async (text, part) => {
        const files = queuedOf(answers.read(keepAs));
        await filesMayWait(client, answers.read(keepAs));
        // Sent or taken out in another tab meanwhile: it goes back in as a new one.
        const known = comment && commentsOf(answers.read, post.id).some((c) => c.id === comment.id);
        keepComment(answers, post.id, { ...(known ? { id: comment.id } : {}), text, part: part?.key, files });
        onClose();
      }}
    />
  );
}
