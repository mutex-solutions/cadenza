/** What Add to queue and Skip do, in one line under your first questions; it goes once you have used or sent one. */
import { questionWords } from "@cadenza/app-state";
import { makePref } from "../../../app/prefs.ts";

/** You have queued, skipped or sent an answer on this browser. */
export const answeredBeforePref = makePref<boolean>("cadenza.answered-before", false, (raw) => raw === "1" || raw === "0");

export function QueueHint() {
  if (answeredBeforePref.use()) return null;
  return <p className="cz-hint">{questionWords.queueHint}</p>;
}
