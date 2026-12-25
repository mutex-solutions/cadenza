import { useState } from "react";
import { openProposals, queueApprovals, queueRecommended, undoableApprovals, undoApprovals, type Asked } from "@cadenza/app-state";
import { useSettled } from "../../sharing/useSettled.ts";
import { useAnswers } from "../cards/answers.ts";

/** The buttons that fill the queue: how many proposals one would approve, how many it did that can be undone, and what they do. */
export function useApprovals(asked: readonly Asked[], canQueue: boolean | undefined) {
  const answers = useAnswers();
  const [ids, setIds] = useState<readonly string[]>([]);
  const open = canQueue ? openProposals(asked, answers.read).length : 0;
  // Every press counts, also one that brings the same ids back.
  const [presses, setPresses] = useState(0);
  const settled = useSettled(String(presses));
  const pressed = () => setPresses((n) => n + 1);
  return {
    // One proposal is approved at the question itself.
    open: open > 1 ? open : 0,
    approved: undoableApprovals(asked, ids, answers.read).length,
    /** Grows with every approval. */
    approvals: ids.length,
    /** After a press another button may have come under the pointer: a double click must not press that too. */
    fresh: presses > 0 && !settled,
    recommend: () => {
      queueRecommended(answers, asked);
      pressed();
    },
    approve: () => {
      setIds([...ids, ...queueApprovals(answers, asked)]);
      pressed();
    },
    undo: () => {
      undoApprovals(answers, asked, ids);
      setIds([]);
      pressed();
    },
  };
}
