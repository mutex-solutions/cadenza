// What the artifact screens say about corrections, parts and readers, on the web and the phone. Kept out of the
// shared strings, which the web app loads before anything shows.

import type { ReplyView } from "@cadenza/app-transport/api";

export const answerWords = {
  whichPart: "Which part? (optional)",
  again: "Answer again",
  /** On an answer somebody else gave, which its owner may take back until the agent has it. */
  takeBack: "Take back",
  correction: "Correction",
  correctionHint: (agent: string, another = false) =>
    `${agent} already has ${another ? "an" : "your"} answer. A new one goes as a correction.`,
  correctionSent: (agent: string) => `Correction sent to ${agent}`,
  correctionTakenBack: (agent: string) => `Taken back. ${agent} keeps your earlier answer`,
  /** Opens and closes the text of an answered question that is cut to two lines. */
  showAll: "Show all",
  showLess: "Show less",
  corrected: "You corrected this since",
  /** In an artifact others write in, where it may have been somebody else. */
  correctedBy: (who: string) => `${who} corrected this since`,
  sessionEnded: (agent: string) => `That ${agent} session has ended, so it can't get a new answer. Add a comment instead.`,
  /** On a comment about a version that isn't the latest. */
  olderVersion: (n?: number) => `There's a newer version. This goes with ${n ? `version ${n}, ` : ""}the one you were reading.`,
  notSent: "Not sent",
  yourComment: "Your comment",
  /** What a comment is about that names no part. */
  wholeVersion: "the whole version",
  /** On the artifact, while comments written here wait: "1 comment not sent". */
  commentsNotSent: (n: number) => `${n} ${n === 1 ? "comment" : "comments"} not sent`,
  /** Beside words whose send failed or was cut off, once the error itself is gone. */
  notSentYet: "Not sent yet. Your text is still here to send.",
  takenBack: "You took this comment back, so it isn't there. Send it again to add it as a new one.",
  unsent: {
    viewsOnly: "You can only view this now. Your text is still here to copy.",
    gone: "This is no longer available. Your text is still here to copy.",
    newVersion: "A new version arrived before you sent this. Your text is still here to copy.",
    answered: "This was already answered. Your text is still here to copy.",
    /** Two answered at once, and somebody else's came first. */
    skippedBy: (who: string) => `${who} just skipped this. Your text is still here to copy.`,
    answeredBy: (who: string) => `${who} just answered. Your text is still here to copy.`,
    closed: "This question was closed before your answer arrived. Your text is still here to copy.",
    withdrawn: "The agent took this question back before you sent this. Your text is still here to copy.",
    ended: "The agent's session ended before you sent this. Your text is still here to copy.",
  },
};

/**
 * What a reply the agent doesn't have says. It stays with the session it is for; on a server that doesn't name that one
 * (to), only a correction does, and anything else goes to the next.
 */
export function notPickedUp(r: Pick<ReplyView, "correction" | "session_ended" | "to">): string {
  return (r.correction || r.to) && r.session_ended ? "Not picked up: the agent's session has ended" : "Not picked up yet";
}

/**
 * Whether the agent has a comment. toPeople: no agent made what it is on, so nothing is said until one has it. An answer
 * is for the agent that asked, wherever it stands.
 */
export function commentState(
  r: Pick<ReplyView, "delivered" | "correction" | "session_ended" | "to" | "question">,
  toPeople: boolean,
): string {
  if (r.delivered) return "Agent has it";
  return toPeople && !r.to && !r.question ? "" : notPickedUp(r);
}

/** What you can say to a proposal. */
export const decisionNames = { approve: "Approve", change: "Change", reject: "Reject" };

/** The canvas editor's line about who can read it. */
export function readersLine(n: number): string {
  return `Readable by ${n} agent ${n === 1 ? "session" : "sessions"} once you publish.${n > 0 ? " Don't paste secrets here." : ""}`;
}
