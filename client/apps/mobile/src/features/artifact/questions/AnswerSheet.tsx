import { StyleSheet } from "react-native";
import { answerWords, askedText, canSend, questionWords, wordsKey } from "@cadenza/app-state";
import { choicesOf, wordsLabel } from "../../../lib/questionCard";
import { htmlToText } from "../../../lib/text";
import { MONO, SANS, useTheme } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Note } from "../../../ui/Note";
import { Sheet } from "../../../ui/Sheet";
import { Text, TextInput } from "../../../ui/Text";
import { RecipientLine } from "../Recipient";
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
  const id = sheet?.name === "answer" ? sheet.id : "";
  const again = sheet?.name === "answer" && !!sheet.again;
  const [words, keep] = useWords(again ? wordsKey.again(id) : wordsKey.answer(id));
  const asked = questions.asked.find((a) => a.q.id === id);
  // A question answered or taken back meanwhile takes no more words here; its Not sent card has them.
  const takes = again ? asked?.state === "answered" || asked?.state === "skipped" : asked?.state === "open";
  if (!asked || !takes) return null;
  const { q } = asked;
  const ended = again && !!asked.reply?.session_ended;
  const goes = questions.goesOf(asked, again);
  const agent = questions.agentOf(asked);
  const ready = !ended && canSend(q, words);
  const busy = questions.busy === id;
  const label = wordsLabel(q, words);
  return (
    <Sheet
      visible
      title={again ? answerWords.again : label}
      onClose={props.onClose}
      testID="answer-sheet"
      footer={
        ready || (again && !ended) ? (
          <>
            {questions.canQueue && !again ? (
              <Button
                testID="answer-queue"
                title={questionWords.addToQueue}
                disabled={busy || goes.blocked}
                onPress={() => questions.act(id, "queue")}
              />
            ) : null}
            <Button
              testID="answer-send"
              title={questionWords.send}
              kind="accent"
              busy={busy}
              disabled={!ready || goes.blocked}
              onPress={() => questions.act(id, "send", undefined, again)}
            />
          </>
        ) : (
          <Button testID="answer-done" title="Done" onPress={props.onClose} />
        )
      }
    >
      <Text style={[styles.question, { color: colors.text2 }]}>{htmlToText(askedText(q))}</Text>
      {q.proposal_html ? (
        <Text style={[styles.proposal, { color: colors.text, borderColor: colors.line, backgroundColor: colors.sheet }]}>
          {htmlToText(q.proposal_html)}
        </Text>
      ) : null}
      {again ? (
        <>
          <Text style={[styles.hint, { color: colors.text2 }]}>
            {ended ? answerWords.sessionEnded(agent) : answerWords.correctionHint(agent)}
          </Text>
          {ended ? null : <Choices choices={choicesOf(q, words)} onChoose={(i) => questions.act(id, "choose", i, true)} />}
        </>
      ) : null}
      {ended ? null : (
        <Field
          testID="answer-text"
          label={label}
          startHere={!again}
          editable={!busy}
          value={words.note ?? ""}
          onChange={(note) => keep({ ...words, note, sending: undefined, failed: undefined })}
        />
      )}
      {!ended && q.proposal_html && words.decision === "change" ? (
        <Field
          testID="answer-why"
          label={questionWords.addReason}
          editable={!busy}
          value={words.why ?? ""}
          onChange={(why) => keep({ ...words, why, sending: undefined, failed: undefined })}
        />
      ) : null}
      {ended ? null : <RecipientLine who={goes.who} sessionId={goes.sessionId} pick={(to) => keep({ ...words, to })} />}
      {questions.errors[id] ? <Note tone="error">{questions.errors[id]}</Note> : null}
    </Sheet>
  );
}

/** A box that grows with what you write. */
function Field(props: {
  testID: string;
  label: string;
  value: string;
  editable: boolean;
  /** Opens the keyboard here. */
  startHere?: boolean;
  onChange: (text: string) => void;
}) {
  const { colors } = useTheme();
  return (
    <TextInput
      testID={props.testID}
      // eslint-disable-next-line jsx-a11y/no-autofocus -- you opened the sheet to write: the keyboard is what comes next
      autoFocus={props.startHere}
      multiline
      editable={props.editable}
      value={props.value}
      onChangeText={props.onChange}
      placeholder={props.label}
      placeholderTextColor={colors.muted}
      accessibilityLabel={props.label}
      selectionColor={colors.accent}
      style={[styles.input, { color: colors.text, borderColor: colors.lineStrong, backgroundColor: colors.surface }]}
    />
  );
}

const styles = StyleSheet.create({
  question: { fontFamily: SANS, fontSize: 16, lineHeight: 23 },
  proposal: { borderWidth: 1, borderRadius: 12, padding: 14, fontFamily: SANS, fontSize: 16, lineHeight: 23 },
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  input: {
    borderWidth: 1,
    borderRadius: 12,
    minHeight: 96,
    padding: 14,
    fontFamily: MONO,
    fontSize: 16,
    lineHeight: 22,
    textAlignVertical: "top",
  },
});
