import { useState } from "react";
import { commentPart, dropComment, keepComment, questionWords, type Goes, type QueuedComment, type WordsStore } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { Button } from "../../../ui/Button";
import { Field } from "../../../ui/Field";
import { Sheet } from "../../../ui/Sheet";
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
  const [changing, setChanging] = useState<QueuedComment | null>(null);
  const text = changing?.text ?? "";
  return (
    <>
      {props.comments.map((c) => (
        <WaitingRow
          key={c.id}
          title={c.text}
          line={[questionWords.comment, commentPart(c, post)].filter(Boolean).join(" · ")}
          busy={props.busy}
          goes={props.goesOf(c)}
          onGoes={(to) => keepComment(store, post.id, { ...c, to })}
          onChange={() => setChanging(c)}
          onTakeOut={() => dropComment(store, post.id, c.id)}
        />
      ))}
      <Sheet
        visible={!!changing}
        title="Comment"
        onClose={() => setChanging(null)}
        testID="change-comment"
        footer={
          <Button
            testID="change-comment-keep"
            title={questionWords.addToQueue}
            kind="accent"
            disabled={!text.trim()}
            onPress={() => {
              if (changing) keepComment(store, post.id, changing);
              setChanging(null);
            }}
          />
        }
      >
        <Field
          label="Comment"
          value={text}
          onChangeText={(t) => setChanging((c) => c && { ...c, text: t })}
          multiline
          testID="change-comment-text"
        />
      </Sheet>
    </>
  );
}
