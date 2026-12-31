import { useLitText } from "../sharing/useLitText";
import { useContext, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import {
  agentLabel,
  agoText,
  answerSummary,
  type AnsweredCard as Answered,
  answerWords,
  correctionArrived,
  isAnothers,
  notPickedUp,
  askedText,
  questionWords,
  wordsKey,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { htmlToText } from "../../lib/text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { Message } from "../../ui/Message";
import { RichText } from "../../ui/RichText";
import { LiveText } from "../../ui/spoken";
import { ReviewCard } from "./ReviewCard";
import { useWords } from "./useWords";
import { WritersContext } from "./writers";

/** How much of the question shows until Show all. */
const ASKED_LINES = 2;

/**
 * An answer, kept on the version it was given on: what was asked, who said what, when, and whether the agent has it.
 * Once it does, Answer again sends a correction: of a question in a sheet (onAgain), of a review below the card, where
 * one half written is open again. When the session that asked has ended, it says so instead.
 */
export function AnsweredCard(props: { card: Answered; agent: string; posts: PostView[]; onDone: () => void; onAgain?: () => void }) {
  const { colors } = useTheme();
  const light = useLitText();
  const { client } = useApp();
  const { toast } = useShell();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { question, reply, canTakeBack, canAnswerAgain } = props.card;
  const who = useContext(WritersContext).who(reply);
  const anothers = isAnothers(who);
  const [words] = useWords(wordsKey.again(question.id));
  const [opened, setOpened] = useState(
    () =>
      !words.sending &&
      Object.values(words).some(Boolean) &&
      (anothers ||
        !correctionArrived(
          words,
          reply,
          props.posts.find((p) => p.id === reply.post),
        )),
  );
  // Laid out in full first: only then is it known how many lines there are.
  const [lines, setLines] = useState(0);
  const [whole, setWhole] = useState(false);
  const long = lines > ASKED_LINES;
  const clipped = long && !whole;
  const again = opened && canAnswerAgain && !props.onAgain;
  const ended = !!reply.session_ended;
  const agent = agentLabel(props.agent);
  const picked = reply.delivered ? `${agent} has it` : notPickedUp(reply);
  const asked = htmlToText(askedText(question)) || reply.question_text || "";

  async function takeBack() {
    setBusy(true);
    setError("");
    try {
      await client.call("reply-take-back", { params: { id: reply.id } });
      toast(reply.correction ? answerWords.correctionTakenBack(agent) : "Taken back. Nothing was sent");
      props.onDone();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <View
        testID="answered-card"
        accessibilityLabel={anothers ? S.member.answered : "Your answer"}
        style={[styles.card, { backgroundColor: colors.sheet2, borderLeftColor: colors.good }]}
      >
        {asked ? (
          <Text
            testID="asked"
            numberOfLines={clipped ? ASKED_LINES : undefined}
            onTextLayout={clipped ? undefined : (e) => setLines(e.nativeEvent.lines.length)}
            style={[styles.asked, { color: colors.mutedOnFill }]}
          >
            {asked}
          </Text>
        ) : null}
        {long ? (
          <LinkButton testID="asked-all" label={whole ? answerWords.showLess : answerWords.showAll} onPress={() => setWhole(!whole)} />
        ) : null}
        {question.proposal_html ? (
          <RichText testID="answered-proposal" style={[styles.asked, { color: colors.text2 }]} html={question.proposal_html} />
        ) : null}
        <View testID="answered-row" style={styles.row}>
          <View style={[styles.ck, { backgroundColor: colors.good }]}>
            <Icon name="check" size={12} color={colors.bg} strokeWidth={2.8} />
          </View>
          <Text style={[styles.summary, { color: colors.text }]}>{light(answerSummary(reply, props.posts, who), reply)}</Text>
          {canTakeBack ? (
            <LinkButton
              label={reply.skipped ? questionWords.answerAfterAll : anothers ? answerWords.takeBack : questionWords.change}
              accessibilityLabel={reply.skipped ? questionWords.answerAfterAll : anothers ? answerWords.takeBack : "Change your answer"}
              disabled={busy}
              onPress={() => void takeBack()}
            />
          ) : null}
          {canAnswerAgain ? (
            <LinkButton
              testID="answer-again"
              label={again ? "Cancel" : reply.skipped ? questionWords.answerAfterAll : answerWords.again}
              onPress={props.onAgain ?? (() => setOpened(!again))}
            />
          ) : null}
        </View>
        <Text style={[styles.small, { color: reply.delivered ? colors.good : colors.mutedOnFill }]}>
          {[agoText(reply.created_at), reply.correction ? answerWords.correction : "", picked].filter(Boolean).join(" · ")}
        </Text>
        {again && ended ? <Message>{answerWords.sessionEnded(agent)}</Message> : null}
        {error ? <LiveText style={[styles.small, { color: colors.danger }]}>{error}</LiveText> : null}
      </View>
      {again && !ended ? (
        <ReviewCard
          threadId={reply.thread}
          q={question}
          agent={props.agent}
          has={reply.to}
          latestPostId={reply.post}
          posts={props.posts}
          again
          another={anothers}
          onDone={props.onDone}
        />
      ) : null}
    </>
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
  // With large text the action goes under the words.
  row: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 10 },
  ck: { width: 20, height: 20, borderRadius: 10, alignItems: "center", justifyContent: "center" },
  summary: { flex: 1, minWidth: "65%", fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  small: { fontFamily: MONO, fontSize: 12.5 },
});
