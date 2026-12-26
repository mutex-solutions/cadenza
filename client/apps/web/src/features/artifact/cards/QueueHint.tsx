/** What Add to queue and Skip do, under the first open question. */
import { useState } from "react";
import { questionWords } from "@cadenza/app-state";
import { makePref } from "../../../app/prefs.ts";

/** You have queued, skipped or sent an answer on this browser. */
export const answeredBeforePref = makePref<boolean>("cadenza.answered-before", false, (raw) => raw === "1" || raw === "0");

export function QueueHint() {
  // Answering further down must not shrink the first card and move the part being read.
  const [answered] = useState(answeredBeforePref.get);
  if (answered) return null;
  return <p className="cz-hint">{questionWords.queueHint}</p>;
}
