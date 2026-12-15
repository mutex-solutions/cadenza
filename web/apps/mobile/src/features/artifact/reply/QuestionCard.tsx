/** An open question from the agent: pick a choice, write an answer, add photos, or dismiss it. */
import { useState } from "react";
import { Pressable, Text, TextInput, View } from "react-native";
import { uploadFiles } from "@cadenza/app-transport";
import type { QuestionView } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../../context";
import { htmlToText } from "../../../lib/text";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Message } from "../../../ui/Message";
import { PhotoRow } from "./PhotoRow";
import { replyStyles as styles } from "./replyStyles";
import { usePhotos } from "./usePhotos";

export function QuestionCard(props: { q: QuestionView; colors: Colors; onSent: () => void }) {
  const { client } = useApp();
  const { q, colors } = props;
  const [choice, setChoice] = useState<string | undefined>();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ph = usePhotos();

  async function send() {
    setBusy(true);
    setError("");
    try {
      const files = await uploadFiles(client, ph.photos);
      await client.call("answer", {
        params: { id: q.id },
        body: {
          choice,
          text: text.trim() || undefined,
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

  async function dismiss() {
    setBusy(true);
    try {
      await client.call("dismiss", { params: { id: q.id } });
      props.onSent();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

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
        <Button title="Send answer" kind="primary" onPress={send} busy={busy} disabled={!choice && !text.trim() && !ph.photos.length} />
        <Button title="Dismiss" onPress={dismiss} disabled={busy} />
      </View>
    </View>
  );
}
