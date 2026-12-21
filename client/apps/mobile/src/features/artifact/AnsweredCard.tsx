import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agentLabel, agoText, answerSummary, type AnsweredCard as Answered } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { htmlToText } from "../../lib/text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";

/** An answer you sent, kept on the version it was given on: what was asked, what you said, when, and whether the agent has it. */
export function AnsweredCard(props: { card: Answered; agent: string; onDone: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { question, reply, canTakeBack } = props.card;
  const asked = htmlToText(question.text_html) || reply.question_text || "";

  async function takeBack() {
    setBusy(true);
    setError("");
    try {
      await client.call("reply-take-back", { params: { id: reply.id } });
      toast("Taken back. Nothing was sent");
      props.onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View
      testID="answered-card"
      accessibilityLabel="Your answer"
      style={[styles.card, { backgroundColor: colors.sheet2, borderLeftColor: colors.good }]}
    >
      {asked ? (
        <Text numberOfLines={2} style={[styles.asked, { color: colors.muted }]}>
          {asked}
        </Text>
      ) : null}
      <View style={styles.row}>
        <View style={[styles.ck, { backgroundColor: colors.good }]}>
          <Icon name="check" size={12} color={colors.bg} strokeWidth={2.8} />
        </View>
        <Text style={[styles.summary, { color: colors.text }]}>{answerSummary(reply)}</Text>
        {canTakeBack ? (
          <LinkButton label="Take back" accessibilityLabel="Take back your answer" disabled={busy} onPress={() => void takeBack()} />
        ) : null}
      </View>
      <Text style={[styles.small, { color: reply.delivered ? colors.good : colors.muted }]}>
        {agoText(reply.created_at)} · {reply.delivered ? `${agentLabel(props.agent)} has it` : "Not picked up yet"}
      </Text>
      {error ? <Text style={[styles.small, { color: colors.danger }]}>{error}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingVertical: 12,
    paddingHorizontal: 16,
    gap: 6,
    marginHorizontal: 16,
    marginTop: 16,
  },
  asked: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
  row: { flexDirection: "row", alignItems: "center", gap: 10 },
  ck: { width: 20, height: 20, borderRadius: 10, alignItems: "center", justifyContent: "center" },
  summary: { flex: 1, fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  small: { fontFamily: MONO, fontSize: 12.5 },
});
