/** The reply form on the selected post: a note or a verdict, with photos. */
import { useState } from "react";
import { Text, TextInput, View } from "react-native";
import { uploadFiles } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../../context";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Message } from "../../../ui/Message";
import { PhotoRow } from "./PhotoRow";
import { replyStyles as styles } from "./replyStyles";
import { usePhotos } from "./usePhotos";

export interface ReplyFormProps {
  /** The post the reply is about, fixed when the panel opened. */
  postId: string;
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

  async function send(kind: "note" | "verdict", verdict?: "approve" | "request_changes") {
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
          files: files.length ? files : undefined,
        },
      });
      setText("");
      ph.setPhotos([]);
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
      <TextInput
        accessibilityLabel="Your note"
        placeholder={S.artifact.writeNote}
        placeholderTextColor={colors.muted}
        multiline
        value={text}
        onChangeText={setText}
        style={[styles.input, { color: colors.text, borderColor: colors.line }]}
      />
      <PhotoRow count={ph.photos.length} onAdd={ph.add} colors={colors} />
      {ph.error || error ? <Message kind="error">{ph.error || error}</Message> : null}
      <View style={styles.row}>
        <Button title={S.artifact.sendNote} kind="primary" onPress={() => send("note")} busy={busy} disabled={!hasBody} />
      </View>
      <View style={styles.row}>
        <Button title={S.artifact.askForChanges} onPress={() => send("verdict", "request_changes")} disabled={busy} />
        <Button title={S.artifact.approve} kind="primary" onPress={() => send("verdict", "approve")} disabled={busy} />
      </View>
    </View>
  );
}
