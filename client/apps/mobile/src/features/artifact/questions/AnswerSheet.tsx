import { useContext, useId, useMemo, useRef } from "react";
import { StyleSheet } from "react-native";
import { answerWords, askedText, attachArtifactWords, canSend, questionWords, wordsKey } from "@cadenza/app-state";
import { choicesOf, wordsLabel } from "../../../lib/questionCard";
import { MONO, SANS, useTheme } from "../../../theme";
import { Button } from "../../../ui/Button";
import { SheetField } from "../../../ui/SheetField";
import { Note } from "../../../ui/Note";
import { RichText } from "../../../ui/RichText";
import { Sheet } from "../../../ui/Sheet";
import { Text } from "../../../ui/Text";
import { RecipientLine } from "../Recipient";
import { ArtifactReminder } from "../attach/ArtifactReminder";
import { ArtifactsRow } from "../attach/ArtifactsRow";
import { AttachRow } from "../attach/AttachRow";
import { wordsPlace } from "../attach/attaching";
import { useAttached } from "../attach/useAttached";
import { WritersContext } from "../writers";
import { useWords } from "../useWords";
import { Choices } from "./Choices";
import type { QuestionSheet } from "./useAnswering";
import type { Questions } from "./useQuestions";

/**
 * Where you write your own words for a question, or answer it again. What you type is kept as you type it; ×, the
 * background and Android Back only close the sheet. The buttons stay above the keyboard.
 */
export function AnswerSheet(props: { questions: Questions; sheet: QuestionSheet | null; onClose: () => void }) {
  const { colors } = useTheme();
  const { questions, sheet } = props;
  const titleId = useId();
  const openPicker = useRef<() => void>(null);
  const id = sheet?.name === "answer" ? sheet.id : "";
  const pick = sheet?.name === "answer" ? sheet.pick : undefined;
  const again = sheet?.name === "answer" && !!sheet.again;
  const key = again ? wordsKey.again(id) : wordsKey.answer(id);
  const [words, keep] = useWords(key);
  const { store } = questions;
  const attached = useAttached(
    useMemo(() => wordsPlace(store, key), [store, key]),
    () => questions.clearError(id),
  );
  const { who } = useContext(WritersContext);
  const asked = questions.asked.find((a) => a.q.id === id);
  // A question answered or taken back meanwhile takes no more words here; its Not sent card has them.
  const takes = again ? asked?.state === "answered" || asked?.state === "skipped" : asked?.state === "open";
  if (!asked || !takes) return null;
  const { q } = asked;
  const ended = again && !!asked.reply?.session_ended;
  const goes = questions.goesOf(asked, again);
  const agent = questions.agentOf(asked);
  const ready = !ended && canSend(q, words);
  const offersSend = ready || (again && !ended);
  const busy = questions.busy === id;
  const label = wordsLabel(q, words);
  return (
    <Sheet
      visible
      title={again ? answerWords.again : label}
      titleId={titleId}
      onClose={props.onClose}
      testID="answer-sheet"
      onShow={() => {
        if (busy || ended) return;
        if (pick === "artifact") openPicker.current?.();
        else if (pick === "files" || pick === "picture") void attached.pick(pick === "files" ? "files" : "library");
      }}
      footer={
        offersSend ? (
          <>
            {words.artifacts ? (
              <ArtifactReminder artifacts={words.artifacts} />
            ) : questions.canQueue && !again ? (
              <Button
                testID="answer-queue"
                title={questionWords.addToQueue}
                disabled={busy || attached.goingUp || goes.blocked}
                onPress={() => questions.act(id, "queue")}
              />
            ) : null}
            <Button
              testID="answer-send"
              title={questionWords.send}
              kind="accent"
              busy={busy}
              disabled={!ready || attached.goingUp || goes.blocked}
              onPress={() => questions.act(id, "send", undefined, again)}
            />
          </>
        ) : (
          <Button testID="answer-done" title="Done" onPress={props.onClose} />
        )
      }
    >
      <RichText style={[styles.question, { color: colors.text2 }]} html={askedText(q)} />
      {q.proposal_html ? (
        <RichText
          style={[styles.proposal, { color: colors.text, borderColor: colors.line, backgroundColor: colors.sheet }]}
          html={q.proposal_html}
        />
      ) : null}
      {again ? (
        <>
          <Text style={[styles.hint, { color: colors.text2 }]}>
            {ended ? answerWords.sessionEnded(agent) : answerWords.correctionHint(agent, who(asked.reply) !== "You")}
          </Text>
          {ended ? null : <Choices choices={choicesOf(q, words)} onChoose={(i) => questions.act(id, "choose", i, true)} />}
        </>
      ) : null}
      {ended ? null : (
        <SheetField
          testID="answer-text"
          label={label}
          titleId={again ? undefined : titleId}
          // eslint-disable-next-line jsx-a11y/no-autofocus -- you opened the sheet to write: the keyboard is what comes next
          autoFocus={!again && !pick}
          multiline
          editable={!busy}
          value={words.note ?? ""}
          selectionColor={colors.accent}
          style={[styles.input, { borderColor: colors.edge }]}
          onChangeText={(note) => keep({ ...words, note, sending: undefined, failed: undefined })}
        />
      )}
      {!ended && q.proposal_html && words.decision === "change" ? (
        <SheetField
          testID="answer-why"
          label={questionWords.addReason}
          multiline
          editable={!busy}
          value={words.why ?? ""}
          selectionColor={colors.accent}
          style={[styles.input, { borderColor: colors.edge }]}
          onChangeText={(why) => keep({ ...words, why, sending: undefined, failed: undefined })}
        />
      ) : null}
      {ended ? null : (
        <AttachRow attached={attached} off={busy} needsWords={!ready} said={questions.errors[id]}>
          <ArtifactsRow
            openPicker={openPicker}
            words={words}
            reminderInFooter={offersSend}
            off={busy}
            onChange={(artifacts) => {
              questions.clearError(id);
              keep({ ...words, artifacts, sending: undefined, failed: undefined });
            }}
          />
        </AttachRow>
      )}
      {words.artifacts && questions.canQueue && !again ? (
        <Text style={[styles.hint, { color: colors.text2 }]}>{attachArtifactWords.notQueued}</Text>
      ) : null}
      {ended ? null : <RecipientLine who={goes.who} sessionId={goes.sessionId} pick={(to) => keep({ ...words, to })} />}
      {questions.errors[id] ? <Note tone="error">{questions.errors[id]}</Note> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  question: { fontFamily: SANS, fontSize: 16, lineHeight: 23 },
  proposal: { borderWidth: 1, borderRadius: 12, padding: 14, fontFamily: SANS, fontSize: 16, lineHeight: 23 },
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  input: {
    borderRadius: 12,
    minHeight: 96,
    padding: 14,
    fontSize: 16,
    lineHeight: 22,
    textAlignVertical: "top",
  },
});
