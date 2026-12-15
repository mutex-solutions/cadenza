/** The reply form on the latest post: a note, a comment pinned to a spot, or a verdict, with photos. */
import { useState } from "react";
import { Text, TextInput, View } from "react-native";
import { uploadFiles } from "@cadenza/app-transport";
import type { Spot } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../../context";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Message } from "../../../ui/Message";
import { PhotoRow } from "./PhotoRow";
import { replyStyles as styles } from "./replyStyles";
import { pinnedSpotText } from "./replyText";
import { usePhotos } from "./usePhotos";

export interface ReplyFormProps {
  /** The post the reply is about. */
  postId: string;
  /** A spot the owner picked for a pinned comment, if any. */
  spot: { postId: string; spot: Spot } | null;
  onPickSpot: (postId: string) => void;
  onClearSpot: () => void;
  onSent: () => void;
  colors: Colors;
}

export function ReplyForm(props: ReplyFormProps) {
  const { client } = useApp();
  const { colors } = props;
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ph = usePhotos();

  async function send(kind: "note" | "comment" | "verdict", verdict?: "approve" | "request_changes") {
    setBusy(true);
    setError("");
    try {
      const files = await uploadFiles(client, ph.photos);
      await client.call("add-reply", {
        body: {
          post_id: props.postId,
          kind,
          text: text.trim() || undefined,
          verdict,
          spot: kind === "comment" ? props.spot?.spot : undefined,
          files: files.length ? files : undefined,
        },
      });
      setText("");
      ph.setPhotos([]);
      props.onClearSpot();
      props.onSent();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const hasBody = !!text.trim() || ph.photos.length > 0;
  return (
    <View style={[styles.card, { borderColor: colors.line }]}>
      <Text style={{ color: colors.text, fontWeight: "600" }}>About the latest work</Text>
      {props.spot ? (
        <View style={styles.row}>
          <Text style={{ color: colors.muted, flex: 1 }}>Pinned to {pinnedSpotText(props.spot.spot)}</Text>
          <Button title="Remove pin" onPress={props.onClearSpot} />
        </View>
      ) : null}
      <TextInput
        accessibilityLabel="Your note"
        placeholder={props.spot ? "Your comment on this spot" : "Write a note"}
        placeholderTextColor={colors.muted}
        multiline
        value={text}
        onChangeText={setText}
        style={[styles.input, { color: colors.text, borderColor: colors.line }]}
      />
      <PhotoRow count={ph.photos.length} onAdd={ph.add} colors={colors} />
      {ph.error || error ? <Message kind="error">{ph.error || error}</Message> : null}
      <View style={styles.row}>
        {props.spot ? (
          <Button title="Send comment" kind="primary" onPress={() => send("comment")} busy={busy} disabled={!text.trim()} />
        ) : (
          <>
            <Button title="Send note" kind="primary" onPress={() => send("note")} busy={busy} disabled={!hasBody} />
            <Button title="Pin to a spot" onPress={() => props.onPickSpot(props.postId)} disabled={busy} />
          </>
        )}
      </View>
      <View style={styles.row}>
        <Button title="Approve" onPress={() => send("verdict", "approve")} disabled={busy} />
        <Button title="Request changes" kind="danger" onPress={() => send("verdict", "request_changes")} disabled={busy} />
      </View>
    </View>
  );
}
