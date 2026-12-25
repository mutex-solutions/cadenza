/** The reply form on the selected post: a note, with photos. */
import { View } from "react-native";
import { Text, TextInput } from "../../../ui/Text";
import { answerWords, wordsKey } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Message } from "../../../ui/Message";
import { PhotoRow } from "./PhotoRow";
import { replyStyles as styles } from "./replyStyles";
import { usePhotoReply } from "./usePhotoReply";

export interface ReplyFormProps {
  /** The post the note is about, fixed when the panel opened. */
  post: { id: string; title: string };
  /** Which version of the work the post is; a question has no number. */
  version?: number;
  /** True when a newer round arrived after the panel opened. */
  stale?: boolean;
  onSent: () => void;
  colors: Colors;
}

export function ReplyForm(props: ReplyFormProps) {
  const { colors } = props;
  const { text, setText, hint, busy, error, ph, run } = usePhotoReply(props.onSent, wordsKey.comment(props.post.id), "text");

  const send = () =>
    run(async (client, files, trimmed) => {
      await client.call("add-reply", {
        body: { post_id: props.post.id, kind: "note", text: trimmed || undefined, files: files.length ? files : undefined },
      });
    });

  const hasBody = !!text.trim() || ph.photos.length > 0;
  return (
    <View style={[styles.card, { borderColor: colors.line }]}>
      <Text style={{ color: colors.text, fontWeight: "600" }}>
        {props.version ? `About version ${props.version}` : "About"}: {props.post.title || "Untitled"}
      </Text>
      {props.stale ? <Message kind="error">{answerWords.olderVersion(props.version)}</Message> : null}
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
      {hint ? <Text style={{ color: colors.text2 }}>{hint}</Text> : null}
      <View style={styles.row}>
        <Button title={S.artifact.sendNote} kind="primary" onPress={() => void send()} busy={busy} disabled={!hasBody} />
      </View>
    </View>
  );
}
