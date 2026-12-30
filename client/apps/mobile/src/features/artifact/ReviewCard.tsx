import { useContext, useEffect, useMemo, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import {
  agentLabel,
  agoText,
  answerWords,
  artifactsBody,
  attachArtifactWords,
  askedText,
  changesBody,
  correctionRecipient,
  postParts,
  questionWords,
  recipient,
  saidIn,
  sameWords,
  sendWords,
  wordsKey,
  type AgentRef,
  type PostPart,
  type Words,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { FileRef, PostView, QuestionView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useSendError } from "../../app/useWhenBack";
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
import { useVeryLargeText } from "../../ui/useLargeText";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { ArtifactsRow } from "./attach/ArtifactsRow";
import { AttachRow } from "./attach/AttachRow";
import { wordsPlace } from "./attach/attaching";
import { useAttached } from "./attach/useAttached";
import { cardStyles } from "./cardStyles";
import { CommentRows } from "./questions/CommentRows";
import { ALL } from "./questions/useAnswering";
import type { Questions } from "./questions/useQuestions";
import { RecipientLine, useRecipient } from "./Recipient";
import { useWords, useWordsStore } from "./useWords";
import { WritersContext } from "./writers";

type Verdict = "approve" | "request_changes";

/**
 * The agent wants your OK: Approve or Request changes. What waits in the queue goes with the decision. It can be taken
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
  another?: boolean;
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
  const { owner, answering } = useContext(WritersContext);
  const agent = agentLabel(props.agent);
  const key = props.again ? wordsKey.again(q.id) : wordsKey.changes(q.id);
  const [words, keep, whileSending] = useWords(key);
  const store = useWordsStore();
  const attached = useAttached(
    useMemo(() => wordsPlace(store, key), [store, key]),
    () => setFailed(""),
  );
  const note = words.text ?? "";
  const to = useRecipient((access) => (props.again ? correctionRecipient(props.has, access) : recipient(q.asked_by, access)));
  const goes = to.sessionId ? { session_id: to.sessionId } : {};
  /** Changed words are new ones: the send on its way, or that failed, was of others. */
  const write = (change: Words) => keep({ ...words, ...change, sending: undefined, failed: undefined });
  const [changes, setChanges] = useState(!!note || !!words.files);
  const opening = useOpeningTap(changes);
  const [asked, setAsked] = useState(false);
  const changesField = useFieldFocus(asked);
  const large = useVeryLargeText();
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useSendError(saidIn(words));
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
      setFailed(err);
    } finally {
      setSending(false);
    }
  }

  /** The files of a request for changes, once they are all up. */
  const upFirst = async (verdict: Verdict): Promise<FileRef[]> =>
    verdict === "request_changes" && attached.files.length ? attached.settle() : [];

  const decide = (verdict: Verdict, done: string, text?: string, part?: PostPart) => {
    if (queue && along) {
      const pressed = queue.pressed();
      const sendAll = (files: FileRef[]) => {
        const review = {
          questionId: q.id,
          verdict,
          ...(text ? { text } : {}),
          ...(part ? { part } : {}),
          ...(files.length ? { files } : {}),
          ...goes,
        };
        return queue.sendAll(review, pressed);
      };
      // An approval drops the files of a request for changes written before it.
      if (verdict === "approve" || !attached.files.length) return void sendAll([]).then((ok) => ok && attached.sent());
      setSending(true);
      setFailed("");
      return void upFirst(verdict)
        .then(sendAll)
        .then(
          (ok) => ok && attached.sent(),
          (err: unknown) => setFailed(err),
        )
        .finally(() => setSending(false));
    }
    void run(async () => {
      const files = await upFirst(verdict);
      const going = { ...words, files: store.read(key).files };
      // Words written while a file still went up are not the ones being sent, and stay.
      const keepSent = sameWords(store.read(key), going) ? whileSending(going) : () => undefined;
      // Approving drops a request for changes written before it.
      const out = await sendWords(keepSent, going, async () =>
        to.sent(
          client.call("answer", {
            params: { id: q.id },
            body: {
              verdict,
              ...(text ? (part ? await changesBody(client, text, part) : { text }) : {}),
              ...(files.length ? { files } : {}),
              ...(verdict === "request_changes" ? artifactsBody(words) : {}),
              ...(postId ? { post_id: postId } : {}),
              ...(props.again ? { again: true } : {}),
              ...goes,
            },
          }),
        ),
      );
      attached.sent();
      haptics.success();
      toast(
        props.again ? answerWords.correctionSent(agent) : done,
        () => void client.call("reply-take-back", { params: { id: out.reply } }).then(props.onDone, (e: unknown) => toast(errorText(e))),
      );
    });
  };

  // What waits goes in one send, which takes no artifacts.
  const alone = along && !!words.artifacts;
  const text = note.trim() || undefined;
  const parts = changes ? postParts(post) : [];
  const part = parts.find((p) => p.key === words.part);
  // Files go alone too, but what points at a part needs words.
  const enough = !!text || (attached.files.length ? !part : along);
  return (
    <View {...opening} testID="ask-card" style={[cardStyles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={[cardStyles.head, large && cardStyles.headLarge]}>
        <FermataIcon size={15} color={colors.accentInk} />
        <Text style={[cardStyles.who, { color: colors.accentInk }]}>{agent} wants your OK</Text>
        <Text style={[styles.when, { color: colors.mutedOnFill }, large && cardStyles.whenLarge]}>{agoText(q.created_at)}</Text>
      </View>
      <RichText style={[cardStyles.question, { color: colors.text }]} html={askedText(q)} />
      {stale ? <Text style={[cardStyles.small, { color: colors.danger }]}>{S.artifact.staleReview}</Text> : null}
      {props.again ? (
        <Text style={[cardStyles.small, { color: colors.text2 }]}>{answerWords.correctionHint(agent, props.another)}</Text>
      ) : null}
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
          style={[styles.note, { borderColor: colors.edge, backgroundColor: colors.sheet }]}
        />
      ) : null}
      {changes ? (
        <AttachRow attached={attached} off={busy} needsWords={!enough} said={error}>
          {!along || alone ? <ArtifactsRow words={words} off={busy} onChange={(artifacts) => write({ artifacts })} /> : null}
        </AttachRow>
      ) : null}
      {changes && alone ? <Text style={[cardStyles.small, { color: colors.text2 }]}>{attachArtifactWords.notQueued}</Text> : null}
      <RecipientLine {...to.line} />
      {answering && !props.again ? <Text style={[cardStyles.small, { color: colors.mutedOnFill }]}>{answering}</Text> : null}
      <NotSent error={error} own={!!failed} before={!!words.failed && !busy} />
      {along ? (
        <Text testID="review-sends" style={[cardStyles.small, { color: colors.text2 }]}>
          {held || queue?.sends}
        </Text>
      ) : null}
      <View style={cardStyles.actions}>
        {!owner && (stale || (!props.again && to.line.who?.blocked)) ? (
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
            disabled={!enough || alone || attached.goingUp || stale || !!held || to.blocked}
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

/** Why the decision wasn't sent, or that an earlier send of it failed (`before`). The bar says why Send all failed: only its `own` error is said here. */
function NotSent({ error, own, before }: { error?: string; own: boolean; before: boolean }) {
  const { colors } = useTheme();
  if (!error) return before ? <Text style={[cardStyles.small, { color: colors.text2 }]}>{answerWords.notSentYet}</Text> : null;
  return (
    <LiveText quiet={!own} accessibilityRole="alert" style={[cardStyles.small, { color: colors.danger }]}>
      {error}
    </LiveText>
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
