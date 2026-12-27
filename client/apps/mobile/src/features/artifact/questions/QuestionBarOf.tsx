import { QuestionBar } from "./QuestionBar";
import { ALL } from "./useAnswering";
import type { Questions } from "./useQuestions";

/** The bar that leads through an artifact's questions, while it has any to lead to. */
export function QuestionBarOf({ questions: qs, onList }: { questions: Questions; onList: () => void }) {
  if (!qs.bar.show) return null;
  return (
    <QuestionBar
      text={qs.bar.text}
      overall={qs.bar.overall}
      quiet={qs.inView.quiet}
      onPrevious={qs.previous}
      onNext={qs.next}
      onList={onList}
      waiting={qs.waiting}
      sending={qs.busy === ALL}
      held={!!qs.held}
      error={qs.waiting ? qs.failed || (qs.heldQuietly ? "" : qs.held) : ""}
      note={qs.offline || (qs.heldQuietly ? qs.held : "")}
      onSendAll={() => void qs.sendAll()}
    />
  );
}
