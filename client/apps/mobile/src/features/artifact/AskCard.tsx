import { useEffect, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import {
  agentLabel,
  answerWords,
  changesBody,
  correctionRecipient,
  postParts,
  recipient,
  sendWords,
  shortAgo,
  wordsKey,
  type AgentRef,
  type PostPart,
  type Words,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { htmlToText } from "../../lib/text";
import { MONO, SANS, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Chip } from "../../ui/Chip";
import { FermataIcon } from "../../ui/Icon";
import { RecipientLine, useRecipient } from "./Recipient";
import { useWords } from "./useWords";

import { haptics } from "../../native/haptics";
/**
 * A question card: pick an answer and Send, or for a review Approve or Ask for changes. An answer can be taken back
 * until the agent picks it up. again sends it as a correction of an answer the agent already has.
 */
export function AskCard(props: {
  q: QuestionView;
  agent: string;
  onDone: () => void;
  latestPostId?: string;
  /** The versions: a request for changes can point at a part of the one reviewed. */
  posts?: PostView[];
  again?: boolean;
  /** Who has the first answer: a correction goes only there. */
  has?: AgentRef;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const { q } = props;
  const [words, keep, whileSending] = useWords(
    props.again ? wordsKey.again(q.id) : q.review ? wordsKey.changes(q.id) : wordsKey.answer(q.id),
  );
  const choice = words.choice ?? undefined;
  const note = (q.review ? words.text : words.note) ?? "";
  /** Changed words are new ones: the send on its way, or that failed, was of others. */
  const write = (change: Words) => keep({ ...words, ...change, sending: undefined, failed: undefined });
  const setNote = (text: string) => write({ [q.review ? "text" : "note"]: text });
  // The note opens with the first choice and stays open.
  const [opened, setOpened] = useState(!!choice);
  const setChoice = (c: string | undefined) => {
    write({ choice: c });
    if (c) setOpened(true);
  };
  const [changes, setChanges] = useState(!!q.review && !!note);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const to = useRecipient((access) => (props.again ? correctionRecipient(props.has, access) : recipient(q.asked_by, access)));
  const [openedRound, setOpenedRound] = useState<string | undefined>(q.post_id || props.latestPostId);

  async function send(body: { choice?: string; text?: string; verdict?: string; post_id?: string }, done: string, at?: PostPart) {
    setBusy(true);
    setError("");
    try {
      // Approving drops a request for changes written before it.
      const out = await sendWords(whileSending(words), words, async () => {
        const full = at && body.text ? { ...body, ...(await changesBody(client, body.text, at)) } : body;
        const answer = { ...full, ...(props.again ? { again: true } : {}), session_id: to.sessionId };
        return to.sent(client.call("answer", { params: { id: q.id }, body: answer }));
      });
      haptics.success();
      props.onDone();
      toast(
        props.again ? answerWords.correctionSent(agentLabel(props.agent)) : done,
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
  // Without choices the text is the answer, not a note to one.
  const noteField = q.review
    ? { placeholder: "What should change?", label: "What should change" }
    : q.choices?.length
      ? { placeholder: "Add a note (optional)", label: "Note, optional" }
      : { placeholder: "Your answer", label: "Your answer" };
  const selectedPostId = q.post_id || openedRound || props.latestPostId;
  const stale = !!q.review && !!selectedPostId && !!props.latestPostId && selectedPostId !== props.latestPostId;
  const round = selectedPostId ? { post_id: selectedPostId } : {};
  const parts = q.review && changes ? postParts(props.posts?.find((p) => p.id === selectedPostId)) : [];
  const part = parts.find((p) => p.key === words.part);
  return (
    <View testID="ask-card" style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={styles.whoRow}>
        <FermataIcon size={15} color={colors.accentInk} />
        <Text style={[styles.who, { color: colors.accentInk }]}>
          {agentLabel(props.agent)} {q.review ? "wants your OK" : "asks"}
        </Text>
        <Text style={[styles.when, { color: colors.muted }]}>{agoText(q.created_at)}</Text>
      </View>
      <Text style={[styles.question, { color: colors.text }]}>{htmlToText(q.text_html)}</Text>
      {stale ? <Text style={[styles.error, { color: colors.danger }]}>{S.artifact.staleReview}</Text> : null}
      {props.again ? (
        <Text style={[styles.laterText, { color: colors.text2 }]}>{answerWords.correctionHint(agentLabel(props.agent))}</Text>
      ) : null}
      {parts.length ? (
        <View style={styles.parts} accessibilityLabel={answerWords.whichPart}>
          <Text style={[styles.laterText, styles.partsLabel, { color: colors.text2 }]}>{answerWords.whichPart}</Text>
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
      {!q.review ? (
        <View style={styles.choices} accessibilityRole="radiogroup">
          {(q.choices ?? []).map((c, i) => {
            const on = choice === c;
            return (
              <Pressable
                key={c}
                accessibilityRole="radio"
                accessibilityLabel={`${i + 1}. ${c}`}
                accessibilityState={{ checked: on }}
                onPress={() => setChoice(on ? undefined : c)}
                style={({ pressed }) => [
                  styles.choice,
                  { backgroundColor: colors.sheet, borderColor: on ? colors.accent : colors.line, borderWidth: on ? 2 : 1 },
                  on && styles.choiceOn,
                  { transform: [{ scale: pressed ? 0.985 : 1 }] },
                ]}
              >
                <View style={[styles.rad, { borderColor: on ? colors.accent : colors.lineStrong }]}>
                  {on ? <View style={[styles.radDot, { backgroundColor: colors.accent }]} /> : null}
                </View>
                <Text style={[styles.choiceText, { color: colors.text }]}>{c}</Text>
              </Pressable>
            );
          })}
        </View>
      ) : null}
      {(q.review && changes) || (!q.review && (opened || !!note || !(q.choices?.length ?? 0))) ? (
        <TextInput
          testID="ask-note"
          value={note}
          onChangeText={setNote}
          placeholder={noteField.placeholder}
          placeholderTextColor={colors.muted}
          accessibilityLabel={noteField.label}
          selectionColor={colors.accent}
          multiline
          style={[styles.note, { color: colors.text, borderColor: colors.lineStrong, backgroundColor: colors.sheet }]}
        />
      ) : null}
      <RecipientLine {...to.line} />
      {error ? <Text style={[styles.error, { color: colors.danger }]}>{error}</Text> : null}
      {words.failed && !error && !busy ? <Text style={[styles.laterText, { color: colors.text2 }]}>{answerWords.notSentYet}</Text> : null}
      {q.review ? (
        <View style={styles.actions}>
          {stale || (!props.again && to.line.who?.blocked) ? (
            <Button testID="dismiss-review" title={S.artifact.dismiss} size="small" grow onPress={() => void dismiss()} busy={busy} />
          ) : null}
          {changes ? (
            <Button
              title={S.artifact.send}
              kind="accent"
              size="small"
              grow
              busy={busy}
              disabled={!text || stale || to.blocked}
              onPress={() => send({ verdict: "request_changes", text, ...round }, S.artifact.askedForChanges, part)}
            />
          ) : (
            <>
              <Button
                testID="ask-changes"
                title={S.artifact.askForChanges}
                size="small"
                grow
                disabled={stale}
                onPress={() => setChanges(true)}
              />
              <Button
                testID="approve"
                title={S.artifact.approve}
                kind="accent"
                size="small"
                grow
                busy={busy}
                disabled={stale || to.blocked}
                onPress={() => send({ verdict: "approve", ...round }, `Approved. Sent to ${to.other ?? agentLabel(props.agent)}`)}
              />
            </>
          )}
        </View>
      ) : (
        <View style={styles.sendRow}>
          <Text style={[styles.later, styles.laterText, { color: colors.muted }]}>
            {choice || note || !q.choices?.length ? "" : "Optional"}
          </Text>
          <Button
            testID="send-answer"
            title={S.artifact.send}
            kind="accent"
            size="small"
            busy={busy}
            disabled={(!choice && !text) || to.blocked}
            onPress={() => send({ choice, text }, "Answer sent")}
          />
        </View>
      )}
    </View>
  );
}

/** "4m ago", "just now": the card's time. */
function agoText(ms: number): string {
  const t = shortAgo(ms);
  return t === "now" ? "just now" : `${t} ago`;
}

const styles = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingTop: 14,
    paddingHorizontal: 16,
    paddingBottom: 16,
    gap: 12,
    marginHorizontal: 16,
    marginTop: 22,
  },
  whoRow: { flexDirection: "row", alignItems: "center", gap: 6 },
  who: { fontFamily: MONO, fontSize: 13, fontWeight: "600", flex: 1 },
  when: { fontFamily: MONO, fontSize: 12 },
  question: { fontFamily: SANS, fontSize: 19, lineHeight: 27, fontWeight: "500" },
  choices: { gap: 8 },
  parts: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  partsLabel: { width: "100%" },
  choice: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    minHeight: 50,
    borderRadius: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  choiceOn: { paddingVertical: 11, paddingHorizontal: 13 },
  rad: { width: 20, height: 20, borderRadius: 10, borderWidth: 1.5, alignItems: "center", justifyContent: "center" },
  radDot: { width: 10, height: 10, borderRadius: 5 },
  choiceText: { fontFamily: MONO, fontSize: 16, fontWeight: "500", flexShrink: 1 },
  note: {
    borderWidth: 1,
    borderRadius: 12,
    minHeight: 48,
    paddingHorizontal: 14,
    paddingTop: 13,
    paddingBottom: 13,
    fontFamily: MONO,
    fontSize: 16,
    lineHeight: 22,
  },
  error: { fontFamily: MONO, fontSize: 13 },
  actions: { flexDirection: "row", flexWrap: "wrap", gap: 10, paddingTop: 2 },
  sendRow: { flexDirection: "row", alignItems: "center", gap: 10, paddingTop: 2 },
  later: { flex: 1 },
  laterText: { fontFamily: MONO, fontSize: 13 },
});
