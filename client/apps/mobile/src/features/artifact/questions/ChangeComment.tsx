import { useEffect, useMemo, useRef, useState } from "react";
import {
  filesMayWait,
  keepComment,
  keptOf,
  questionWords,
  queuedOf,
  saidIn,
  type QueuedComment,
  type WordsStore,
} from "@cadenza/app-state";
import { useSendError } from "../../../app/useWhenBack";
import { useApp } from "../../../context";
import { Button } from "../../../ui/Button";
import { Field } from "../../../ui/Field";
import { Note } from "../../../ui/Note";
import { Sheet } from "../../../ui/Sheet";
import { AttachRow } from "../attach/AttachRow";
import { useAttached } from "../attach/useAttached";

/** The words and files of a comment that waits, to change. Closed without keeping them, it waits as it was. */
export function ChangeComment(props: { comment: QueuedComment; postId: string; store: WordsStore; onClose: () => void }) {
  const { client } = useApp();
  const { comment, onClose } = props;
  const [text, setText] = useState(comment.text);
  const [busy, setBusy] = useState(false);
  const [files, setFiles] = useState(() => keptOf(comment.files));
  const [error, setError] = useSendError(saidIn({ text, files }));
  // Read at once by what goes up, so it isn't the state of the last render.
  const [now] = useState(() => ({ files, closed: false, kept: false }));
  const place = useMemo(
    () => ({
      read: () => now.files,
      keep: (next: string | undefined) => {
        now.files = next;
        setFiles(next);
      },
    }),
    [now],
  );
  const attached = useAttached(place, () => setError(""));
  // Closed, what was added here belongs to nothing.
  const last = useRef(attached);
  last.current = attached;
  useEffect(() => {
    now.closed = false;
    return () => {
      now.closed = true;
      // Those of the comment as it waits are still needed.
      if (!now.kept) now.files = keptOf(comment.files);
      last.current.sent();
    };
  }, [now, comment]);
  const keep = async () => {
    setBusy(true);
    setError("");
    try {
      if (attached.files.length) await attached.settle();
      await filesMayWait(client, { files: now.files });
      // Closed meanwhile: it waits as it was.
      if (now.closed) return;
      keepComment(props.store, props.postId, { ...comment, text, files: queuedOf({ files: now.files }) });
      now.kept = true;
      onClose();
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Sheet
      visible
      title="Comment"
      onClose={onClose}
      testID="change-comment"
      footer={
        <Button
          testID="change-comment-keep"
          title={questionWords.addToQueue}
          kind="accent"
          busy={busy}
          disabled={(comment.spot || comment.part ? !text.trim() : !text.trim() && !attached.files.length) || attached.goingUp}
          onPress={() => void keep()}
        />
      }
    >
      <Field label="Comment" value={text} onChangeText={setText} editable={!busy} multiline testID="change-comment-text" />
      <AttachRow attached={attached} off={busy} needsWords={!text.trim() && !!(comment.spot || comment.part)} said={error} />
      {error ? <Note tone="error">{error}</Note> : null}
    </Sheet>
  );
}
