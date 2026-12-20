import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import type { Spot } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/** Where a comment goes: one post, and the spot picked on it. */
export interface CommentTarget {
  postId: string;
  spot: Spot;
}

/**
 * Comment on a part of the artifact (the mock's `commentSheet`): after you
 * tap a block or a spot, write what you think; it pins there for the agent
 * to read, like the web's pinned comments.
 */
export function CommentSheet(props: { target: CommentTarget | null; agent: string; onClose: () => void; onSent: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setText("");
    setError("");
  }, [props.target]);

  async function send() {
    if (!props.target) return;
    setBusy(true);
    setError("");
    try {
      await client.call("add-reply", {
        body: { post_id: props.target.postId, kind: "comment", text: text.trim(), spot: props.target.spot },
      });
      toast(`Comment sent to ${props.agent}`);
      props.onSent();
      props.onClose();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const where = props.target?.spot.block ? `On “${props.target.spot.block}”` : "On the spot you picked";
  return (
    <Sheet visible={props.target !== null} title="Comment" onClose={props.onClose} testID="comment-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>{where}. The agent reads it with this version.</Text>
      <Field label="Comment" value={text} onChangeText={setText} multiline placeholder="What should change here?" testID="comment-text" />
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title="Send" kind="accent" busy={busy} disabled={!text.trim()} onPress={() => void send()} testID="comment-send" />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
