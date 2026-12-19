/** An open question from the agent: pick a choice, write an answer, add photos, or dismiss it. */
import { useState } from "react";
import { Pressable, View } from "react-native";
import { Text, TextInput } from "../../../ui/Text";
import type { QuestionView } from "@cadenza/app-transport/api";
import { htmlToText } from "../../../lib/text";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Message } from "../../../ui/Message";
import { AskCard } from "../AskCard";
import { PhotoRow } from "./PhotoRow";
import { replyStyles as styles } from "./replyStyles";
import { usePhotoReply } from "./usePhotoReply";

export function QuestionCard(props: { q: QuestionView; agent: string; latestPostId?: string; colors: Colors; onSent: () => void }) {
  const { q, colors } = props;
  const [choice, setChoice] = useState<string | undefined>();
  const { text, setText, busy, error, ph, run, quietly } = usePhotoReply(props.onSent);

  if (q.review) {
    return <AskCard q={q} agent={props.agent} latestPostId={props.latestPostId} onDone={props.onSent} />;
  }

  const send = () =>
    run(async (client, files, trimmed) => {
      await client.call("answer", {
        params: { id: q.id },
        body: { choice, text: trimmed || undefined, files: files.length ? files : undefined },
      });
    });

  const dismiss = () => quietly((client) => client.call("dismiss", { params: { id: q.id } }));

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
            onPress={() => setChoice(choice === c ? undefined : c)}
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
      {ph.error || error ? <Message kind="error">{ph.error || error}</Message> : null}
      <View style={styles.row}>
        <Button
          title="Send answer"
          kind="primary"
          onPress={() => void send()}
          busy={busy}
          disabled={!choice && !text.trim() && !ph.photos.length}
        />
        <Button title="Dismiss" onPress={() => void dismiss()} disabled={busy} />
      </View>
    </View>
  );
}
