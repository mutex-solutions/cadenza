import { useState } from "react";
import {
  commentPart,
  commentWords,
  dropComment,
  keepComment,
  keptFiles,
  keptOf,
  questionWords,
  type Goes,
  type QueuedComment,
  type WordsStore,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useApp } from "../../../context";
import { attachingOf } from "../attach/attaching";
import { ChangeComment } from "./ChangeComment";
import { WaitingRow } from "./WaitingRow";

/** The comments that wait on a version, each with the part it is about. Change opens its words in a sheet. */
export function CommentRows(props: {
  comments: readonly QueuedComment[];
  post: PostView;
  store: WordsStore;
  goesOf: (c: QueuedComment) => Goes;
  /** They are on their way. */
  busy: boolean;
}) {
  const { post, store } = props;
  const { client, sourceId } = useApp();
  const [changing, setChanging] = useState<QueuedComment | null>(null);
  return (
    <>
      {props.comments.map((c) => (
        <WaitingRow
          key={c.id}
          title={commentWords(c)}
          line={[questionWords.comment, commentPart(c, post)].filter(Boolean).join(" · ")}
          busy={props.busy}
          goes={props.goesOf(c)}
          onGoes={(to) => keepComment(store, post.id, { ...c, to })}
          onChange={() => setChanging(c)}
          onTakeOut={() => {
            dropComment(store, post.id, c.id);
            attachingOf(client, sourceId).free(keptFiles(keptOf(c.files)));
          }}
        />
      ))}
      {changing ? <ChangeComment comment={changing} postId={post.id} store={store} onClose={() => setChanging(null)} /> : null}
    </>
  );
}
