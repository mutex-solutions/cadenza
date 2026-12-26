import { useEffect, useMemo, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import {
  agentLabel,
  commentRecipient,
  describeSpot,
  endSpotTry,
  filesMayWait,
  onDevice,
  onSpots,
  questionWords,
  sendWithFiles,
  spotDraft,
  spotOnce,
  stillThere,
  TakenBackError,
  wordsKey,
} from "@cadenza/app-state";
import type { FileRef, PostView, Spot } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { AttachRow } from "./attach/AttachRow";
import { wordsPlace } from "./attach/attaching";
import { useAttached } from "./attach/useAttached";
import { RecipientLine, useRecipient } from "./Recipient";
import { useSpotDraft } from "./useSpotDraft";
import { useWordsStore } from "./useWords";

/** Where a comment goes: one post, and the spot picked on it. */
export interface CommentTarget {
  postId: string;
  spot: Spot;
}

/**
 * Comment on a part of the artifact: it pins on the block or spot you tapped, for the agent to read. Closing it keeps
 * what you wrote for that part.
 */
export function CommentSheet(props: {
  target: CommentTarget | null;
  /** The artifact's agent. */
  agent: string;
  /** The version the target is on: it names its parts, and a comment goes to the agent that made it, on your own version to the artifact's. */
  post?: PostView;
  /** The spot is on a picture that is open under the sheet. */
  overPicture?: boolean;
  onClose: () => void;
  onSent: () => void;
  /** Keeps it with what waits to be sent, where there is something to send it with; to is the agent you picked. */
  onQueue?: (target: CommentTarget, text: string, to?: string, files?: FileRef[]) => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const to = useRecipient((access) => (props.post ? commentRecipient(props.post, access) : undefined), props.target);
  const [text, setText] = useSpotDraft(props.target);
  const store = useWordsStore();
  const { target } = props;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const place = useMemo(() => target && wordsPlace(onSpots(store), wordsKey.spot(target.postId, target.spot)), [store, target]);
  const attached = useAttached(place ?? undefined, () => setError(""));
  useEffect(() => {
    setError("");
    if (props.target) to.check();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once each time it opens
  }, [props.target]);
  const empty = !text.trim();
  // The words went because they arrived after all, or you took them out: what went wrong with them is over.
  useEffect(() => {
    if (empty) setError("");
  }, [empty]);

  async function send() {
    if (!props.target) return;
    setBusy(true);
    setError("");
    const { postId, spot } = props.target;
    const said = { post_id: postId, kind: "comment", text: text.trim(), spot, session_id: to.sessionId };
    let body: (typeof said & { send_id: string }) | undefined;
    try {
      const files = attached.files.length ? await attached.settle() : [];
      body = spotOnce(store, postId, spot, files.length ? { ...said, files } : said);
      await onDevice(store);
      stillThere(await to.sent(client.call("add-reply", { body })));
      const maker = props.post?.made_by?.agent && agentLabel(props.post.made_by.agent);
      toast(`Comment sent to ${to.other ?? (maker || props.agent)}`);
      endSpotTry(store, postId, spot, body.send_id, body.text);
      attached.sent();
      props.onSent();
      props.onClose();
    } catch (e) {
      if (body && e instanceof TakenBackError) endSpotTry(store, postId, spot, body.send_id);
      // Unless the artifact showed meanwhile that it arrived.
      if (spotDraft(store.read, postId, spot)) setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  async function queue() {
    if (!target) return;
    let files: FileRef[] = [];
    if (attached.files.length) {
      setBusy(true);
      setError("");
      try {
        files = await attached.settle();
        await filesMayWait(client, { files: place?.read() });
      } catch (e) {
        return setError(errorText(e));
      } finally {
        setBusy(false);
      }
    }
    // What was changed while a file went up counts; without words left it stays in the field.
    const now = spotDraft(store.read, target.postId, target.spot);
    if (!now.trim()) return;
    props.onQueue?.(target, now, to.other && to.sessionId, files);
    // What waits has them now.
    place?.keep(undefined, true);
    attached.sent();
    setText("");
    props.onClose();
  }

  const off = busy || empty || attached.goingUp || to.blocked;
  const spot = props.target?.spot;
  const where = spot?.block
    ? `On “${describeSpot({ attachment: spot.attachment, block: spot.block }, props.post)}”`
    : "On the spot you picked";
  return (
    <Sheet
      visible={props.target !== null}
      title="Comment"
      clear={props.overPicture}
      onClose={props.onClose}
      testID="comment-sheet"
      footer={
        <>
          {props.onQueue ? (
            <Button testID="comment-queue" title={questionWords.addToQueue} disabled={off} onPress={() => void queue()} />
          ) : null}
          <Button
            title={sendWithFiles("Send", attached.files)}
            kind="accent"
            busy={busy}
            disabled={off}
            onPress={() => void send()}
            testID="comment-send"
          />
        </>
      }
    >
      <Text style={[styles.hint, { color: colors.text2 }]}>{where}. The agent reads it with this version.</Text>
      <Field label="Comment" value={text} onChangeText={setText} multiline placeholder="What should change?" testID="comment-text" />
      <AttachRow attached={attached} off={busy} needsWords={empty} />
      <RecipientLine {...to.line} />
      {error ? <Note tone="error">{error}</Note> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
