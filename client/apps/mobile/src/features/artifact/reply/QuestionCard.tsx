/** An open question from the agent: pick a choice, write an answer, add photos, or dismiss it. */
import { Pressable, View } from "react-native";
import { Text, TextInput } from "../../../ui/Text";
import { recipient, wordsKey } from "@cadenza/app-state";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { htmlToText } from "../../../lib/text";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Message } from "../../../ui/Message";
import { AskCard } from "../AskCard";
import { RecipientLine, useRecipient } from "../Recipient";
import { PhotoRow } from "./PhotoRow";
import { replyStyles as styles } from "./replyStyles";
import { usePhotoReply } from "./usePhotoReply";

export function QuestionCard(props: {
  q: QuestionView;
  agent: string;
  latestPostId?: string;
  posts: PostView[];
  colors: Colors;
  onSent: () => void;
}) {
  const { q, colors } = props;
  const { words, keep, write, hint, text, setText, busy, error, ph, run, quietly } = usePhotoReply(
    props.onSent,
    wordsKey.answer(q.id),
    "note",
  );
  const to = useRecipient((access) => recipient(q.asked_by, access));
  const choice = words.choice ?? undefined;

  if (q.review) {
    return <AskCard q={q} agent={props.agent} latestPostId={props.latestPostId} posts={props.posts} onDone={props.onSent} />;
  }

  const send = () =>
    run(async (client, files, trimmed) => {
      const body = { choice, text: trimmed || undefined, files: files.length ? files : undefined, session_id: to.sessionId };
      await to.sent(client.call("answer", { params: { id: q.id }, body }));
    });

  const dismiss = () =>
    quietly(async (client) => {
      await client.call("dismiss", { params: { id: q.id } });
      keep({});
    });

  return (
    <View style={[styles.card, { borderColor: colors.accent }]}>
      <Text style={{ color: colors.muted, fontSize: 12 }}>{q.waiting ? "The agent is waiting for this" : "Question"}</Text>
      <Text style={{ color: colors.text, fontSize: 16, marginVertical: 6 }}>{htmlToText(q.text_html)}</Text>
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
              }}
            >
              {c}
            </Text>
          </Pressable>
        ))}
      </View>
      <TextInput
        accessibilityLabel="Your answer"
        placeholder={q.choices?.length ? "Add a note (optional)" : "Your answer"}
        placeholderTextColor={colors.muted}
        multiline
        value={text}
        onChangeText={setText}
        style={[styles.input, { color: colors.text, borderColor: colors.line }]}
      />
      <PhotoRow count={ph.photos.length} onAdd={ph.add} colors={colors} />
      <RecipientLine {...to.line} />
      {ph.error || error ? <Message kind="error">{ph.error || error}</Message> : null}
      {hint ? <Text style={{ color: colors.text2 }}>{hint}</Text> : null}
      <View style={styles.row}>
        <Button
          title="Send answer"
          kind="primary"
          onPress={() => void send()}
          busy={busy}
          disabled={(!choice && !text.trim() && !ph.photos.length) || to.blocked}
        />
        <Button title="Dismiss" onPress={() => void dismiss()} disabled={busy} />
      </View>
    </View>
  );
}
