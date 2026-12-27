import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { attachArtifactWords } from "./attachArtifacts.ts";
import { mayChange } from "./authors.ts";
import { describeSpot } from "./spots.ts";

/** An answer that was sent, by you or by somebody else in the artifact, and what you may still do with it. */
export interface AnsweredCard {
  question: QuestionView;
  reply: ReplyView;
  /** True while the agent has not picked it up. */
  canTakeBack: boolean;
  /** True once the agent has it: a new answer goes as a correction. A review only on the latest version. */
  canAnswerAgain: boolean;
}

/** The request cards on an artifact, in the order they show above its body. */
export interface ArtifactCards {
  /** Open reviews, newest first; an earlier round's review can still be dismissed. */
  reviews: QuestionView[];
  /** Open questions; the ones the agent is blocked on first. */
  questions: QuestionView[];
  /** Answers on the latest round, or still waiting to be picked up. */
  answered: AnsweredCard[];
  /** Open questions on other versions than the one shown: a thin line points to them, never a card. */
  elsewhere: QuestionView[];
}

/**
 * Which cards an artifact shows: an open review, open questions, then the recent answers. owner is given on somebody
 * else's artifact, where only your own answers are yours to change.
 */
export function artifactCards(view: ThreadView, postId?: string, owner?: Parameters<typeof mayChange>[1]): ArtifactCards {
  const latestPost = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const shown = postId ?? latestPost;
  // A question belongs to one version; one about no version belongs to the latest.
  const here = (q: QuestionView) => !shown || (q.post_id || latestPost) === shown;
  const open = view.questions.filter((q) => q.status === "open");
  const reviews = open.filter((q) => q.review && here(q)).sort((a, b) => b.created_at - a.created_at);
  const questions = open
    .filter((q) => !q.review && here(q))
    .sort((a, b) => Number(b.waiting) - Number(a.waiting) || a.created_at - b.created_at);
  const elsewhere = open.filter((q) => !here(q));
  return { reviews, questions, answered: answeredCards(view, shown, owner), elsewhere };
}

function answeredCards(view: ThreadView, shown: string | undefined, owner: Parameters<typeof mayChange>[1]): AnsweredCard[] {
  const latestPost = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const version = shown ?? latestPost;
  const byQuestion = new Map<string, ReplyView>();
  for (const r of view.replies) if (r.question) byQuestion.set(r.question, r);
  const cards: AnsweredCard[] = [];
  for (const q of view.questions) {
    const reply = byQuestion.get(q.id);
    if (q.status !== "answered" || !reply) continue;
    // An answer shows only on the version it was given on.
    if ((q.post_id || latestPost) !== version) continue;
    const current = !q.review || (reply.post || q.post_id || latestPost) === latestPost;
    const mine = mayChange(reply, owner);
    cards.push({
      question: q,
      reply,
      canTakeBack: mine && !reply.delivered,
      canAnswerAgain: mine && reply.delivered && current,
    });
  }
  return cards.sort((a, b) => b.reply.created_at - a.reply.created_at);
}

/**
 * What an answered card says: "You approved", "Mai requested changes on Summary · “note” · with photo.webp". who gave
 * the answer (writersOf).
 */
export function answerSummary(reply: ReplyView, posts: PostView[] = [], who = "You"): string {
  return answerParts(reply, posts, who)
    .map((part) => (typeof part === "string" ? part : reply[part.field]))
    .join("");
}

type AnswerPart = string | { field: "text" | "note" };

/** Keep the writer's fields separate from the author, choice, file names and delivery information. */
export function answerParts(reply: ReplyView, posts: PostView[], who: string): AnswerPart[] {
  const lead = (verb: string) => (who ? `${who} ${verb}` : verb.charAt(0).toUpperCase() + verb.slice(1));
  if (reply.skipped) return [lead("skipped this")];
  const count = reply.artifacts?.length;
  const attached = count ? ` · ${attachArtifactWords.count(count)}` : "";
  if (reply.verdict === "approve") return [lead("approved") + attached];
  const note: AnswerPart[] = [];
  for (const field of ["text", "note"] as const) if (reply[field]) note.push(" · “", { field }, "”");
  const names = (reply.files ?? []).map((f) => f.name).join(", ");
  if (names) note.push(` · with ${names}`);
  if (attached) note.push(attached);
  if (reply.decision === "change") return [lead("changed it"), ...note];
  if (reply.decision) return [lead(reply.decision === "approve" ? "approved" : "rejected this"), ...note];
  if (reply.verdict === "request_changes") {
    const post = posts.find((p) => p.id === reply.post);
    return [lead("requested changes") + (reply.spot ? ` on ${describeSpot(reply.spot, post)}` : ""), ...note];
  }
  if (reply.choice) return [lead(`answered ${reply.choice}`), ...note];
  return [lead("answered"), ...(note.length ? note : [" with files"])];
}
