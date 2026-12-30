// What the apps say about questions that come together: the same on the web and the phone.
import { ApiError } from "@cadenza/app-transport";
import type { QuestionView } from "@cadenza/app-transport/api";
import { agentOn, type AgentRef } from "../artifact/editing.ts";
import { decisionNames } from "../artifact/wording.ts";
import { agentLabel } from "../format.ts";
import { askedText } from "./order.ts";

const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

export const questionWords = {
  recommended: "Recommended",
  writeYourOwn: "Write your own…",
  addNote: "Add a note (optional)",
  newWording: "The new wording",
  addReason: "Add a reason…",
  send: "Send",
  addToQueue: "Add to queue",
  skip: "Skip",
  /** What the two do, for somebody who sees them for the first time. */
  queueHint: "Add to queue saves your answer to send later. Skip tells the agent you won't answer.",
  approve: decisionNames.approve,
  change: decisionNames.change,
  reject: decisionNames.reject,
  waiting: "Waiting to be sent",
  takeOut: "Remove",
  sendAll: "Send all",
  useRecommended: "Use recommended for the rest",
  approveOpen: "Approve open proposals",
  all: "All",
  open: "Open",
  questions: "Questions",
  /** Read-only groups stay in place. Up to three are always open. */
  toggleGroup: (n: number, expanded: boolean) => (n > 3 ? `${expanded ? "Hide" : "Show all"} ${count(n, "question")}` : ""),
  previous: "Previous open question",
  next: "Next open question",
  skipped: "Skipped",
  answerAfterAll: "Answer after all",
  withdrawn: "Withdrawn",
  /** In the list, beside a question without an answer. */
  notAnswered: "Not answered",
  nothingOpen: "No open questions",
  comment: "Comment",
  addComment: "Add a comment",
  asking: "Checking with the server…",
  noConnection: "No connection. Your answers are saved on this device.",
  /** The answer got lost, and what was sent may be there. Sending it again is safe: it carries the same id. */
  maybeSent: "The server didn't respond, so this may have gone through. Your answers are saved on this device.",
  /** The server failed: its own words are a status number. */
  notSent: "Not sent. Your answers are saved on this device. Try again.",
  /** A server before 0.3.5, with something in the queue. */
  notTogether: "This server can't send several answers together. Send them one by one, and remove the comments.",
  /** Something that waits is for an agent that can't get it. */
  chooseWho: "The agent these were for can't get them any more. Choose another agent, or remove them.",
  noRoom: "This device is out of storage, so nothing was sent. Free up some space and try again.",
};

/**
 * The words of HTML the server made from Markdown, in one line: for a list. The page never gets this as HTML.
 * @internal Exported for its tests.
 */
export function plainText(html: string): string {
  const names: Record<string, string> = { lt: "<", gt: ">", quot: '"', "#34": '"', "#39": "'", nbsp: " ", amp: "&" };
  return html
    .replace(/<[^>]*>/g, " ")
    .replace(/&(lt|gt|quot|#34|#39|nbsp|amp);/g, (_, name: string) => names[name] ?? "")
    .replace(/\s+/g, " ")
    .replace(/ ([.,;:!?)])/g, "$1")
    .trim();
}

/** A question in one line, with the proposal when it has one: two proposals can ask the same. */
export function askedLine(q: QuestionView): string {
  return [askedText(q), q.proposal_html]
    .filter(Boolean)
    .map((html) => plainText(html ?? ""))
    .join(" · ");
}

/** Why what waits can't go yet: whether the server takes it together is not known, or it doesn't. Empty when it does. */
export function togetherLine(together: boolean | undefined, unreached: boolean): string {
  if (together) return "";
  if (together === false) return questionWords.notTogether;
  return unreached ? questionWords.noConnection : questionWords.asking;
}

/** Why Send all failed, when the server didn't say why: no connection, a lost answer, or a fault of its own. Empty when it did. */
export function notSentLine(error: unknown): string {
  if (!(error instanceof ApiError)) return "";
  // A server whose database was away before it stored anything says so.
  if (error.offline) return error.neverSent || error.reason === "database_away" ? questionWords.noConnection : questionWords.maybeSent;
  return error.status >= 500 ? questionWords.notSent : "";
}

/** "5 waiting": answers and comments you haven't sent. */
export function waitingLine(n: number): string {
  return `${n} waiting`;
}

/** After "Approve open proposals": nothing has gone to the agent yet. */
export function approvedLine(n: number): string {
  return `${n} approved, not sent yet`;
}

export function withdrawnLine(agent: string): string {
  return `${agent} took this question back`;
}

/** Who got what was sent together: "Claude Code", or "Claude Code on laptop and Codex on vm-03". */
export function namesOf(to: readonly AgentRef[], agent: string): string {
  if (to.length < 2) return to[0]?.agent ? agentLabel(to[0].agent) : agent;
  const names = [...new Set(to.map((a) => (a.agent ? agentOn(a) : "another agent")))];
  return names.length < 2 ? (names[0] ?? agent) : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
}

/** After sending: "Sent to Claude Code · 3 still open". */
export function sentLine(agent: string, open: number): string {
  return `Sent to ${agent}${open ? ` · ${open} still open` : ""}`;
}

/** Under Approve and Request changes: "Sends 3 answers and 4 comments". Empty when nothing waits. */
export function sendsLine(answers: number, comments: number): string {
  const parts = [answers && count(answers, "answer"), comments && count(comments, "comment")].filter(Boolean);
  return parts.length ? `Sends ${parts.join(" and ")}` : "";
}

/** At most this many answers and comments go at once. */
export const MAX_ANSWERS = 200;
export const MAX_COMMENTS = 100;

/** Why your decision can't go yet: it never goes with only part of what waits. Empty when all of it fits. */
export function tooMuchLine(answers: number, comments: number): string {
  const over = [
    answers > MAX_ANSWERS && count(answers - MAX_ANSWERS, "answer"),
    comments > MAX_COMMENTS && count(comments - MAX_COMMENTS, "comment"),
  ].filter(Boolean);
  return over.length ? `Too much to send at once. Remove ${over.join(" and ")} first` : "";
}

/** On a version, about another one: "2 questions still wait on version 2", "A review waits in its own tab". */
export function elsewhereLine(
  { count: n, reviews }: { count: number; reviews: number },
  version: number | undefined,
  known: boolean,
): string {
  const where = version ? `on version ${version}` : known ? "in its own tab" : "on another version";
  if (n === 1) return `${reviews ? "A review" : "A question"} is waiting ${where}`;
  return `${n} questions are still waiting ${where}`;
}

/** On a version, about another one: "Unsent comments are still waiting on version 2". */
export function commentsElsewhereLine(version: number | undefined): string {
  return `Unsent comments are still waiting ${version ? `on version ${version}` : "in another tab"}`;
}

/** Questions that are done and folded away: "12 answered · 4 withdrawn". */
export function doneLine(answered: number, withdrawn: number): string {
  return [answered && `${answered} answered`, withdrawn && `${withdrawn} withdrawn`].filter(Boolean).join(" · ");
}

/** Beside the answer the agent recommends: "Recommended · Later edits stay private." */
export function recommendedNote(reason?: string): string {
  return reason ? `${questionWords.recommended} · ${reason}` : questionWords.recommended;
}
