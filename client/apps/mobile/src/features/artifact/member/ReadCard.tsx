import { useLitText } from "../../sharing/useLitText";
import { useContext } from "react";
import { WritersContext } from "../writers";
import { StyleSheet, View } from "react-native";
import { agoText, answeredLine, answerSummary, askedText, questionWords, recommendedNote } from "@cadenza/app-state";
import type { PostView, QuestionView, ReplyView } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { htmlToText } from "../../../lib/text";
import { MONO, useTheme } from "../../../theme";
import { RichText } from "../../../ui/RichText";
import { Text } from "../../../ui/Text";
import { cardStyles } from "../cardStyles";
import { SentFiles } from "./SentFiles";

/** A question on somebody else's artifact with nothing to press: what was asked, its choices, and the answer it got. */
export function ReadCard({ q, reply, posts }: { q: QuestionView; reply?: ReplyView; posts: PostView[] }) {
  const { colors } = useTheme();
  const light = useLitText();
  const { who, owner } = useContext(WritersContext);
  const asked = htmlToText(askedText(q)) || reply?.question_text || "";
  const choices = q.review || reply ? [] : (q.choices ?? []);
  return (
    <View
      testID="read-card"
      accessibilityLabel={reply ? S.member.answered : questionWords.questions}
      style={[cardStyles.card, styles.card, { backgroundColor: colors.sheet2, borderLeftColor: reply ? colors.good : colors.lineStrong }]}
    >
      {asked ? <Text style={[styles.line, styles.asked, { color: colors.text }]}>{asked}</Text> : null}
      {q.proposal_html ? <RichText style={[cardStyles.small, { color: colors.text2 }]} html={q.proposal_html} /> : null}
      {q.proposal_html && q.reason ? <Text style={[cardStyles.small, { color: colors.mutedOnFill }]}>{q.reason}</Text> : null}
      {choices.map((c) => (
        <View key={c} style={styles.choice}>
          <Text style={[cardStyles.small, { color: colors.mutedOnFill }]} accessible={false} importantForAccessibility="no">
            •
          </Text>
          <View style={styles.words}>
            <Text style={[cardStyles.small, { color: colors.text2 }]}>{c}</Text>
            {c === q.recommend ? <Text style={[cardStyles.small, { color: colors.mutedOnFill }]}>{recommendedNote(q.reason)}</Text> : null}
          </View>
        </View>
      ))}
      {reply ? (
        <Text style={[styles.line, { color: colors.text }]}>
          {light(
            owner || reply.author
              ? answerSummary({ ...reply, files: undefined }, posts, who(reply))
              : answeredLine({ ...reply, files: undefined }, posts),
            reply,
          )}
        </Text>
      ) : null}
      <SentFiles files={reply?.files} />
      <Text style={[cardStyles.small, { color: colors.mutedOnFill }]}>
        {reply ? agoText(reply.created_at) : `${S.member.open} · ${agoText(q.created_at)}`}
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { gap: 6, marginTop: 16, paddingTop: 12, paddingBottom: 12 },
  line: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  asked: { fontWeight: "600" },
  choice: { flexDirection: "row", gap: 8 },
  words: { flex: 1 },
});
