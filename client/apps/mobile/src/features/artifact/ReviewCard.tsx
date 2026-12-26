import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import {
  agentLabel,
  agoText,
  answerWords,
  askedText,
  changesBody,
  correctionRecipient,
  postParts,
  questionWords,
  recipient,
  sendWords,
  wordsKey,
  type AgentRef,
  type PostPart,
  type Words,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { haptics } from "../../native/haptics";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Chip } from "../../ui/Chip";
import { Field } from "../../ui/Field";
import { FermataIcon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { RichText } from "../../ui/RichText";
import { LiveText } from "../../ui/spoken";
import { useFieldFocus } from "../../ui/useFieldFocus";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { cardStyles } from "./cardStyles";
import { CommentRows } from "./questions/CommentRows";
import { ALL } from "./questions/useAnswering";
import type { Questions } from "./questions/useQuestions";
import { RecipientLine, useRecipient } from "./Recipient";
import { useWords } from "./useWords";

type Verdict = "approve" | "request_changes";

/**
 * The agent wants your OK: Approve or Ask for changes. What waits in the queue goes with the decision. It can be taken
 * back until the agent picks it up. again sends it as a correction of a decision the agent already has.
 */
export function ReviewCard(props: {
  q: QuestionView;
  agent: string;
  onDone: () => void;
  latestPostId?: string;
  /** The versions: a request for changes can point at a part of the one reviewed. */
  posts?: PostView[];
  again?: boolean;
  /** Who has the first decision: a correction goes only there. */
  has?: AgentRef;
  /** The queue of the version reviewed. */
  questions?: Questions;
  /** Starts picking a part to comment on. */
  onComment?: () => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const { q, questions } = props;
  const agent = agentLabel(props.agent);
  const [words, keep, whileSending] = useWords(props.again ? wordsKey.again(q.id) : wordsKey.changes(q.id));
  const note = words.text ?? "";
  const to = useRecipient((access) => (props.again ? correctionRecipient(props.has, access) : recipient(q.asked_by, access)));
  const goes = to.sessionId ? { session_id: to.sessionId } : {};
  /** Changed words are new ones: the send on its way, or that failed, was of others. */
  const write = (change: Words) => keep({ ...words, ...change, sending: undefined, failed: undefined });
  const [changes, setChanges] = useState(!!note);
  const opening = useOpeningTap(changes);
  const [asked, setAsked] = useState(false);
  const changesField = useFieldFocus(asked);
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState("");
  const [openedRound, setOpenedRound] = useState<string | undefined>(q.post_id || props.latestPostId);
  useEffect(() => {
    if (!openedRound && props.latestPostId) setOpenedRound(props.latestPostId);
  }, [openedRound, props.latestPostId]);

  const postId = q.post_id || openedRound || props.latestPostId;
  const stale = !!postId && !!props.latestPostId && postId !== props.latestPostId;
  const post = props.posts?.find((p) => p.id === postId);
  const queue = !props.again && !stale ? questions : undefined;
  const along = !!queue?.waiting;
  // Never a decision without what waits: not before the server said it takes both, and not on one that doesn't.
  const held = queue?.held ?? "";
  const busy = sending || queue?.busy === ALL;
  const error = failed || queue?.errors[ALL];

  async function run(work: () => Promise<unknown>) {
    setSending(true);
    setFailed("");
    try {
      await work();
      props.onDone();
    } catch (err) {
      setFailed(errorText(err));
    } finally {
      setSending(false);
    }
  }

  const decide = (verdict: Verdict, done: string, text?: string, part?: PostPart) => {
    if (queue && along) {
      return void queue.sendAll({ questionId: q.id, verdict, ...(text ? { text } : {}), ...(part ? { part } : {}), ...goes });
    }
    void run(async () => {
      // Approving drops a request for changes written before it.
      const out = await sendWords(whileSending(words), words, async () =>
        to.sent(
          client.call("answer", {
            params: { id: q.id },
            body: {
              verdict,
              ...(text ? (part ? await changesBody(client, text, part) : { text }) : {}),
              ...(postId ? { post_id: postId } : {}),
              ...(props.again ? { again: true } : {}),
              ...goes,
            },
          }),
        ),
      );
      haptics.success();
      toast(
        props.again ? answerWords.correctionSent(agent) : done,
        () => void client.call("reply-take-back", { params: { id: out.reply } }).then(props.onDone, (e: unknown) => toast(errorText(e))),
      );
    });
  };

  const text = note.trim() || undefined;
  const parts = changes ? postParts(post) : [];
  const part = parts.find((p) => p.key === words.part);
  return (
    <View {...opening} testID="ask-card" style={[cardStyles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={cardStyles.head}>
        <FermataIcon size={15} color={colors.accentInk} />
        <Text style={[cardStyles.who, { color: colors.accentInk }]}>{agent} wants your OK</Text>
        <Text style={[styles.when, { color: colors.mutedOnFill }]}>{agoText(q.created_at)}</Text>
      </View>
      <RichText style={[cardStyles.question, { color: colors.text }]} html={askedText(q)} />
      {stale ? <Text style={[cardStyles.small, { color: colors.danger }]}>{S.artifact.staleReview}</Text> : null}
      {props.again ? <Text style={[cardStyles.small, { color: colors.text2 }]}>{answerWords.correctionHint(agent)}</Text> : null}
      {queue && post ? (
        <CommentRows comments={queue.comments} post={post} store={queue.store} goesOf={queue.commentGoes} busy={busy} />
      ) : null}
      {queue?.canQueue && props.onComment ? (
        <LinkButton testID="review-comment" label={questionWords.addComment} onPress={props.onComment} />
      ) : null}
      {parts.length ? (
        <View style={styles.parts} accessibilityLabel={answerWords.whichPart}>
          <Text style={[cardStyles.small, styles.partsLabel, { color: colors.text2 }]}>{answerWords.whichPart}</Text>
          {parts.map((p) => (
            <Chip
              key={p.key}
              label={p.label}
              accessibilityLabel={p.label}
              pressed={part?.key === p.key}
              onPress={() => write({ part: part?.key === p.key ? undefined : p.key })}
            />
          ))}
        </View>
      ) : null}
      {changes ? (
        <Field
          ref={changesField}
          testID="ask-note"
          label="What should change?"
          inCard
          value={note}
          onChangeText={(t) => write({ text: t })}
          selectionColor={colors.accent}
          multiline
          style={[styles.note, { borderColor: colors.muted, backgroundColor: colors.sheet }]}
        />
      ) : null}
      <RecipientLine {...to.line} />
      {error ? (
        <LiveText accessibilityRole="alert" style={[cardStyles.small, { color: colors.danger }]}>
          {error}
        </LiveText>
      ) : null}
      {words.failed && !error && !busy ? <Text style={[cardStyles.small, { color: colors.text2 }]}>{answerWords.notSentYet}</Text> : null}
      {along ? (
        <Text testID="review-sends" style={[cardStyles.small, { color: colors.text2 }]}>
          {held || queue?.sends}
        </Text>
      ) : null}
      <View style={cardStyles.actions}>
        {stale || (!props.again && to.line.who?.blocked) ? (
          <Button
            testID="dismiss-review"
            title={S.artifact.dismiss}
            size="small"
            grow
            busy={busy}
            onPress={() => void run(() => client.call("dismiss", { params: { id: q.id } }))}
          />
        ) : null}
        {changes ? (
          <Button
            title={S.artifact.send}
            kind="accent"
            size="small"
            grow
            busy={busy}
            disabled={(!text && !along) || stale || !!held || to.blocked}
            onPress={() => decide("request_changes", S.artifact.askedForChanges, text, part)}
          />
        ) : (
          <>
            <Button
              testID="ask-changes"
              title={S.artifact.askForChanges}
              size="small"
              grow
              disabled={stale || busy}
              onPress={() => {
                setChanges(true);
                setAsked(true);
              }}
            />
            <Button
              testID="approve"
              title={S.artifact.approve}
              kind="accent"
              size="small"
              grow
              busy={busy}
              disabled={stale || !!held || to.blocked}
              onPress={() => decide("approve", `Approved. Sent to ${to.other ?? agent}`)}
            />
          </>
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  when: { fontFamily: MONO, fontSize: 12 },
  parts: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  partsLabel: { width: "100%" },
  note: {
    borderRadius: 12,
    minHeight: 48,
    paddingHorizontal: 14,
    paddingTop: 13,
    paddingBottom: 13,
    fontSize: 16,
    lineHeight: 22,
  },
});
