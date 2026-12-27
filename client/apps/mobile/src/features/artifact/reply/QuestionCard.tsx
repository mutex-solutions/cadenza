/** An open question from the agent: pick a choice, write an answer, attach files, or dismiss it. */
import { Pressable, View } from "react-native";
import { Text } from "../../../ui/Text";
import { askedText, questionWords, recipient, wordsKey } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { htmlToText } from "../../../lib/text";
import { MONO, SANS, type Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Field } from "../../../ui/Field";
import { Message } from "../../../ui/Message";
import { ArtifactsRow } from "../attach/ArtifactsRow";
import { AttachRow } from "../attach/AttachRow";
import { RecipientLine, useRecipient } from "../Recipient";
import { replyStyles as styles } from "./replyStyles";
import { useReply } from "./useReply";

export function QuestionCard(props: {
  q: QuestionView;
  /** In your own artifact: only its owner dismisses a question. */
  mine: boolean;
  colors: Colors;
  onSent: () => void;
}) {
  const { q, colors } = props;
  const { words, keep, write, hint, text, setText, busy, error, attached, run, quietly } = useReply(
    props.onSent,
    wordsKey.answer(q.id),
    "note",
  );
  const to = useRecipient((access) => recipient(q.asked_by, access));
  const choice = words.choice ?? undefined;

  // The server takes no answer of files alone.
  const enough = !!choice || !!text.trim();

  const send = () =>
    run(async (client, files, trimmed, _, more) => {
      const body = { choice, text: trimmed || undefined, files: files.length ? files : undefined, ...more, session_id: to.sessionId };
      await to.sent(client.call("answer", { params: { id: q.id }, body }));
    });

  const dismiss = () =>
    quietly(async (client) => {
      await client.call("dismiss", { params: { id: q.id } });
      keep({});
    });

  return (
    <View style={[styles.card, { borderColor: colors.accent }]}>
      <Text style={{ color: colors.muted, fontFamily: MONO, fontSize: 12 }}>
        {q.waiting ? "The agent is waiting for this" : "Question"}
      </Text>
      <Text style={{ color: colors.text, fontFamily: SANS, fontSize: 16, marginVertical: 6 }}>{htmlToText(askedText(q))}</Text>
      <View style={styles.wrap}>
        {(q.choices ?? []).map((c) => (
          <Pressable
            key={c}
            accessibilityRole="radio"
            accessibilityState={{ checked: choice === c }}
            onPress={() => write({ choice: choice === c ? undefined : c })}
            style={[
              styles.chip,
              {
                borderColor: colors.accent,
                backgroundColor: choice === c ? colors.accent : "transparent",
              },
            ]}
          >
            <Text
              style={{
                color: choice === c ? colors.accentText : colors.accent,
                fontFamily: MONO,
              }}
            >
              {c}
            </Text>
          </Pressable>
        ))}
      </View>
      <Field
        testID="reply-answer"
        label={q.choices?.length ? questionWords.addNote : "Your answer"}
        inCard
        multiline
        value={text}
        onChangeText={setText}
        style={styles.input}
      />
      <AttachRow attached={attached} off={busy} needsWords={!enough} said={error}>
        <ArtifactsRow words={words} off={busy} onChange={(artifacts) => write({ artifacts })} />
      </AttachRow>
      <RecipientLine {...to.line} />
      {error ? <Message kind="error">{error}</Message> : null}
      {hint ? <Text style={{ color: colors.text2, fontFamily: MONO }}>{hint}</Text> : null}
      <View style={styles.row}>
        <Button
          title="Send answer"
          kind="primary"
          onPress={() => void send()}
          busy={busy}
          disabled={!enough || attached.goingUp || to.blocked}
        />
        {props.mine ? <Button title="Dismiss" onPress={() => void dismiss()} disabled={busy} /> : null}
      </View>
    </View>
  );
}
