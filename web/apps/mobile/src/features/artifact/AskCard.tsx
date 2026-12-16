import { useEffect, useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { agentLabel, timeAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { QuestionView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { htmlToText } from "../../lib/text";
import { MONO, useTheme } from "../../theme";
import { CardButton } from "./CardButton";

/**
 * A question card (plan §5.4, R32): pick one answer, an optional note, Send.
 * A review asks for your OK instead: Approve, or Ask for changes with a
 * note. Every answer can be taken back from the message until the agent
 * picks it up.
 */
export function AskCard(props: { q: QuestionView; agent: string; onDone: () => void; latestPostId?: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const { q } = props;
  const [choice, setChoice] = useState<string | undefined>();
  const [note, setNote] = useState("");
  const [changes, setChanges] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [openedRound, setOpenedRound] = useState<string | undefined>(q.post_id || props.latestPostId);

  async function send(body: { choice?: string; text?: string; verdict?: string; post_id?: string }, done: string) {
    setBusy(true);
    setError("");
    try {
      const out = await client.call("answer", { params: { id: q.id }, body });
      props.onDone();
      toast(
        done,
        () => void client.call("reply-take-back", { params: { id: out.reply } }).then(props.onDone, (e: unknown) => toast(errorText(e))),
      );
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (!openedRound && props.latestPostId) setOpenedRound(props.latestPostId);
  }, [openedRound, props.latestPostId]);

  async function dismiss() {
    setBusy(true);
    setError("");
    try {
      await client.call("dismiss", { params: { id: q.id } });
      props.onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const text = note.trim() || undefined;
  const selectedPostId = q.post_id || openedRound || props.latestPostId;
  const stale = !!q.review && !!selectedPostId && !!props.latestPostId && selectedPostId !== props.latestPostId;
  const round = selectedPostId ? { post_id: selectedPostId } : {};
  return (
    <View testID="ask-card" style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <Text style={[styles.who, { color: colors.accentInk }]}>
        {agentLabel(props.agent)} {q.review ? "wants your OK" : "asks"}{" "}
        <Text style={{ color: colors.muted }}>· {timeAgo(q.created_at)}</Text>
      </Text>
      <Text style={[styles.question, { color: colors.text }]}>{htmlToText(q.text_html)}</Text>
      {stale ? <Text style={[styles.error, { color: colors.danger }]}>{S.artifact.staleReview}</Text> : null}
      {!q.review
        ? (q.choices ?? []).map((c, i) => (
            <Pressable
              key={c}
              accessibilityRole="radio"
              accessibilityLabel={`${i + 1}. ${c}`}
              accessibilityState={{ checked: choice === c }}
              onPress={() => setChoice(choice === c ? undefined : c)}
              style={[styles.choice, { backgroundColor: colors.sheet, borderColor: choice === c ? colors.accent : colors.line }]}
            >
              <Text style={[styles.choiceText, { color: colors.text }]}>
                <Text style={{ color: choice === c ? colors.accentInk : colors.muted }}>{choice === c ? "◉ " : "○ "}</Text>
                {c}
              </Text>
            </Pressable>
          ))
        : null}
      {!q.review || changes ? (
        <TextInput
          testID="ask-note"
          value={note}
          onChangeText={setNote}
          placeholder={q.review ? "What should change?" : "Optional"}
          placeholderTextColor={colors.muted}
          accessibilityLabel={q.review ? "What should change" : "Note, optional"}
          multiline
          style={[styles.note, { color: colors.text, borderColor: colors.line, backgroundColor: colors.sheet }]}
        />
      ) : null}
      {error ? <Text style={[styles.error, { color: colors.danger }]}>{error}</Text> : null}
      <View style={styles.actions}>
        {q.review ? (
          <>
            {stale ? <CardButton testID="dismiss-review" label={S.artifact.dismiss} onPress={() => void dismiss()} busy={busy} /> : null}
            {changes ? (
              <CardButton
                label={S.artifact.send}
                primary
                busy={busy}
                disabled={!text || stale}
                onPress={() => send({ verdict: "request_changes", text, ...round }, S.artifact.askedForChanges)}
              />
            ) : (
              <>
                <CardButton testID="ask-changes" label={S.artifact.askForChanges} disabled={stale} onPress={() => setChanges(true)} />
                <CardButton
                  testID="approve"
                  label={S.artifact.approve}
                  primary
                  busy={busy}
                  disabled={stale}
                  onPress={() => send({ verdict: "approve", ...round }, `Approved. Sent to ${agentLabel(props.agent)}`)}
                />
              </>
            )}
          </>
        ) : (
          <CardButton
            testID="send-answer"
            label={S.artifact.send}
            primary
            busy={busy}
            disabled={!choice && !text}
            onPress={() => send({ choice, text }, "Answer sent")}
          />
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderLeftWidth: 2, borderRadius: 6, padding: 14, gap: 8, marginHorizontal: 14, marginVertical: 6 },
  who: { fontFamily: MONO, fontSize: 13, fontWeight: "700" },
  question: { fontFamily: MONO, fontSize: 16, lineHeight: 23 },
  choice: { borderWidth: 1, borderRadius: 8, minHeight: 48, paddingHorizontal: 12, justifyContent: "center" },
  choiceText: { fontFamily: MONO, fontSize: 15 },
  note: { borderWidth: 1, borderRadius: 6, minHeight: 44, paddingHorizontal: 10, fontFamily: MONO, fontSize: 14 },
  error: { fontFamily: MONO, fontSize: 13 },
  actions: { flexDirection: "row", gap: 8, justifyContent: "flex-end", flexWrap: "wrap" },
});
