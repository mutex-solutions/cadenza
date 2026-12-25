import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { agentLabel, commentRecipient, describeSpot, questionWords } from "@cadenza/app-state";
import type { PostView, Spot } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { RecipientLine, useRecipient } from "./Recipient";
import { useSpotDraft } from "./useSpotDraft";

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
  onClose: () => void;
  onSent: () => void;
  /** Keeps it with what waits to be sent, where there is something to send it with; to is the agent you picked. */
  onQueue?: (target: CommentTarget, text: string, to?: string) => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const to = useRecipient((access) => (props.post ? commentRecipient(props.post, access) : undefined), props.target);
  const [text, setText] = useSpotDraft(props.target);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setError("");
    if (props.target) to.check();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once each time it opens
  }, [props.target]);

  async function send() {
    if (!props.target) return;
    setBusy(true);
    setError("");
    try {
      const { postId, spot } = props.target;
      const body = { post_id: postId, kind: "comment", text: text.trim(), spot, session_id: to.sessionId };
      await to.sent(client.call("add-reply", { body }));
      const maker = props.post?.made_by?.agent && agentLabel(props.post.made_by.agent);
      toast(`Comment sent to ${to.other ?? (maker || props.agent)}`);
      setText("");
      props.onSent();
      props.onClose();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const spot = props.target?.spot;
  const where = spot?.block
    ? `On “${describeSpot({ attachment: spot.attachment, block: spot.block }, props.post)}”`
    : "On the spot you picked";
  return (
    <Sheet
      visible={props.target !== null}
      title="Comment"
      onClose={props.onClose}
      testID="comment-sheet"
      footer={
        <>
          {props.onQueue ? (
            <Button
              testID="comment-queue"
              title={questionWords.addToQueue}
              disabled={busy || !text.trim() || to.blocked}
              onPress={() => {
                if (props.target) props.onQueue?.(props.target, text, to.other && to.sessionId);
                setText("");
                props.onClose();
              }}
            />
          ) : null}
          <Button
            title="Send"
            kind="accent"
            busy={busy}
            disabled={!text.trim() || to.blocked}
            onPress={() => void send()}
            testID="comment-send"
          />
        </>
      }
    >
      <Text style={[styles.hint, { color: colors.text2 }]}>{where}. The agent reads it with this version.</Text>
      <Field label="Comment" value={text} onChangeText={setText} multiline placeholder="What should change here?" testID="comment-text" />
      <RecipientLine {...to.line} />
      {error ? <Note tone="error">{error}</Note> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
