// What the artifact screens say about corrections, parts and readers, on the web and the phone. Kept out of the
// shared strings, which the web app loads before anything shows.

export const answerWords = {
  whichPart: "Which part? (optional)",
  again: "Answer again",
  correction: "Correction",
  correctionHint: (agent: string) => `${agent} already has your answer. A new one goes as a correction.`,
  correctionSent: (agent: string) => `Correction sent to ${agent}`,
  correctionTakenBack: (agent: string) => `Taken back. ${agent} keeps your earlier answer`,
};

/** The canvas editor's line about who can read it. */
export function readersLine(n: number): string {
  return `Readable by ${n} agent ${n === 1 ? "session" : "sessions"} once you publish.${n > 0 ? " Don't paste secrets here." : ""}`;
}
