// Half-written answers, one per question, kept in the tab they were written in.
export const ANSWER_PREFIX = "cadenza.answer.";

export function forgetAnswers(): void {
  try {
    for (const k of Object.keys(sessionStorage)) if (k.startsWith(ANSWER_PREFIX)) sessionStorage.removeItem(k);
  } catch {
    /* storage blocked: nothing is kept */
  }
}
