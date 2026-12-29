/** The reply form on the selected post: a note, with files. */
import { useContext, useEffect } from "react";
import { View } from "react-native";
import { Text } from "../../../ui/Text";
import { answerWords, commentRecipient, stillThere, wordsKey } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PostView } from "@cadenza/app-transport/api";
import { MONO, type Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Field } from "../../../ui/Field";
import { Message } from "../../../ui/Message";
import { ArtifactsRow } from "../attach/ArtifactsRow";
import { AttachRow } from "../attach/AttachRow";
import { RecipientLine, useRecipient } from "../Recipient";
import { WritersContext } from "../writers";
import { replyStyles as styles } from "./replyStyles";
import { useReply } from "./useReply";

export interface ReplyFormProps {
  /** The post the note is about, fixed when the panel opened. */
  post: Pick<PostView, "id" | "title" | "made_by">;
  /** Which version of the work the post is; a question has no number. */
  version?: number;
  /** True when a newer round arrived after the panel opened. */
  stale?: boolean;
  onSent: () => void;
  colors: Colors;
}

export function ReplyForm(props: ReplyFormProps) {
  const { colors } = props;
  const { words, write, text, setText, hint, busy, error, attached, run } = useReply(props.onSent, wordsKey.comment(props.post.id), "text");

  const { reader } = useContext(WritersContext);
  const to = useRecipient((access) => commentRecipient(props.post, access, reader));
  // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when it opens
  useEffect(() => to.check(), []);
  const send = () =>
    run(async (client, files, trimmed, once, more) => {
      const body = {
        post_id: props.post.id,
        kind: "note",
        text: trimmed || undefined,
        files: files.length ? files : undefined,
        ...more,
        session_id: to.sessionId,
      };
      const sent = await once(body);
      stillThere(await to.sent(client.call("add-reply", { body: sent })));
    });

  const hasBody = !!text.trim() || attached.files.length > 0;
  return (
    <View style={[styles.card, { borderColor: colors.line }]}>
      <Text style={{ color: colors.text, fontFamily: MONO, fontWeight: "600" }}>
        {props.version ? `About version ${props.version}` : "About"}: {props.post.title || "Untitled"}
      </Text>
      {props.stale ? <Message kind="error">{answerWords.olderVersion(props.version)}</Message> : null}
      <Field
        testID="reply-note"
        label="Your note"
        inCard
        placeholder={S.artifact.writeNote}
        multiline
        value={text}
        onChangeText={setText}
        style={styles.input}
      />
      <AttachRow attached={attached} off={busy} needsWords={false} said={error}>
        <ArtifactsRow words={words} off={busy} onChange={(artifacts) => write({ artifacts })} />
      </AttachRow>
      <RecipientLine {...to.line} />
      {error ? <Message kind="error">{error}</Message> : null}
      {hint ? <Text style={{ color: colors.text2, fontFamily: MONO }}>{hint}</Text> : null}
      <View style={styles.row}>
        <Button
          title={S.artifact.sendNote}
          kind="primary"
          onPress={() => void send()}
          busy={busy}
          disabled={!hasBody || attached.goingUp || to.blocked}
        />
      </View>
    </View>
  );
}
