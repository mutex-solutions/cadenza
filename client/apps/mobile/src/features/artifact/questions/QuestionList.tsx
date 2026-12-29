import { useContext, useState } from "react";
import { StyleSheet } from "react-native";
import {
  answerSummary,
  askedLine,
  isAnothers,
  questionWords,
  recommendedRest,
  waitingAnswer,
  wordsKey,
  type Asked,
  type Who,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../../theme";
import { Button } from "../../../ui/Button";
import { Note } from "../../../ui/Note";
import { SectionLabel } from "../../../ui/SectionLabel";
import { Segmented } from "../../../ui/Segmented";
import { Sheet } from "../../../ui/Sheet";
import { Text } from "../../../ui/Text";
import { ApprovedLine, useApprovals } from "./ApproveOpen";
import { CommentRows } from "./CommentRows";
import { ALL } from "./useAnswering";
import type { Questions } from "./useQuestions";
import { WritersContext } from "../writers";
import { Row, WaitingRow } from "./WaitingRow";

const FILTERS = [
  { value: "all", label: questionWords.all },
  { value: "open", label: questionWords.open },
] as const;

const title = (a: Asked) => askedLine(a.q);

function stateLine(a: Asked, who: Who, post?: PostView): string {
  if (a.state === "open") return questionWords.notAnswered;
  if (a.state === "waiting") return questionWords.waiting;
  if (a.state === "withdrawn") return questionWords.withdrawn;
  if (!a.reply) return a.state === "skipped" ? questionWords.skipped : "";
  const by = who(a.reply);
  return a.state === "skipped" && !isAnothers(by) ? questionWords.skipped : answerSummary(a.reply, post ? [post] : [], by);
}

/** All questions of a version. First what waits to be sent, to change or take out; then the others, or only the open ones. */
export function QuestionList(props: { questions: Questions; post?: PostView; visible: boolean; onClose: () => void }) {
  const { colors } = useTheme();
  const { who } = useContext(WritersContext);
  const { questions: qs, post, onClose } = props;
  const [filter, setFilter] = useState<"all" | "open">("all");
  const waiting = qs.asked.filter((a) => a.state === "waiting");
  const rows = qs.asked.filter((a) => (filter === "all" ? a.state !== "waiting" : a.state === "open"));
  const recommended = qs.canQueue ? recommendedRest(qs.asked, qs.store.read).length : 0;
  const approvals = useApprovals(qs, props.visible);
  const goTo = (id: string) => {
    onClose();
    qs.go(id);
  };
  const footer = (
    <>
      {/* The bar under this sheet says it. */}
      {qs.failed ? (
        <Note tone="error" quiet>
          {qs.failed}
        </Note>
      ) : null}
      {qs.offline || qs.held ? <Note>{qs.offline || qs.held}</Note> : null}
      {approvals.approved ? <ApprovedLine count={approvals.approved} onUndo={approvals.undo} /> : null}
      {recommended ? (
        <Button
          testID="use-recommended"
          title={`${questionWords.useRecommended} (${recommended})`}
          disabled={approvals.fresh}
          onPress={approvals.recommend}
        />
      ) : null}
      {approvals.open ? (
        <Button
          testID="approve-open"
          title={`${questionWords.approveOpen} (${approvals.open})`}
          disabled={approvals.fresh}
          onPress={approvals.approve}
        />
      ) : null}
      {qs.waiting ? (
        <Button
          testID="list-send-all"
          title={`${questionWords.sendAll} (${qs.waiting})`}
          kind="accent"
          busy={qs.busy === ALL}
          disabled={!!qs.held || approvals.fresh}
          onPress={() => void qs.sendAll().then((ok) => ok && onClose())}
        />
      ) : null}
    </>
  );
  return (
    <Sheet
      visible={props.visible}
      title={questionWords.questions}
      onClose={onClose}
      step={[...waiting.map((a) => a.q.id), ...qs.comments.map((c) => c.id)].join()}
      testID="question-sheet"
      footer={recommended || approvals.open || qs.waiting ? footer : undefined}
    >
      {qs.canQueue && qs.asked.some((a) => a.state === "open") ? (
        <Text style={[styles.none, { color: colors.text2 }]}>{questionWords.queueHint}</Text>
      ) : null}
      {qs.waiting ? <SectionLabel inSheet>{questionWords.waiting}</SectionLabel> : null}
      {waiting.map((a) => (
        <WaitingRow
          key={a.q.id}
          title={title(a)}
          line={waitingAnswer(a.q, qs.store.read(wordsKey.answer(a.q.id)))}
          busy={qs.busy === ALL}
          goes={qs.goesOf(a)}
          onGoes={(to) => qs.pickFor(a, to)}
          onPress={() => goTo(a.q.id)}
          onChange={() => {
            qs.act(a.q.id, "change");
            goTo(a.q.id);
          }}
          onTakeOut={() => qs.act(a.q.id, "take-out")}
        />
      ))}
      {post ? <CommentRows comments={qs.comments} post={post} store={qs.store} goesOf={qs.commentGoes} busy={qs.busy === ALL} /> : null}
      {qs.asked.length ? <Segmented label="Show" options={FILTERS} value={filter} onChange={setFilter} /> : null}
      {rows.map((a, i) => (
        <Row
          key={a.q.id}
          title={title(a)}
          line={[a.q.group !== rows[i - 1]?.q.group ? a.q.group : "", stateLine(a, who, post)].filter(Boolean).join(" · ")}
          onPress={() => goTo(a.q.id)}
        />
      ))}
      {qs.asked.length && !rows.length ? <Text style={[styles.none, { color: colors.text2 }]}>{questionWords.nothingOpen}</Text> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({ none: { fontFamily: MONO, fontSize: 13, lineHeight: 19 } });
