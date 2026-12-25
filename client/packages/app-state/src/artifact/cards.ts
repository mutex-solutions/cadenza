import type { PostView, QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";
import { describeSpot } from "./spots.ts";

/** An answer you sent: the agent may not have picked it up yet, so it can be taken back. */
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
  /** Your answers on the latest round, or still waiting to be picked up. */
  answered: AnsweredCard[];
  /** Open questions on other versions than the one shown: a thin line points to them, never a card. */
  elsewhere: QuestionView[];
}

/** Which cards an artifact shows: an open review, open questions, then your recent answers. */
export function artifactCards(view: ThreadView, postId?: string): ArtifactCards {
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
  return { reviews, questions, answered: answeredCards(view, shown), elsewhere };
}

function answeredCards(view: ThreadView, shown?: string): AnsweredCard[] {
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
    cards.push({ question: q, reply, canTakeBack: !reply.delivered, canAnswerAgain: reply.delivered && current });
  }
  return cards.sort((a, b) => b.reply.created_at - a.reply.created_at);
}

/** What an answered card says you sent: "You approved", "You asked for changes on Summary · “note” · with photo.webp". */
export function answerSummary(reply: ReplyView, posts: PostView[] = []): string {
  if (reply.skipped) return "You skipped this";
  if (reply.verdict === "approve") return "You approved";
  const names = (reply.files ?? []).map((f) => f.name).join(", ");
  const said = [reply.text, reply.note].filter(Boolean).map((t) => ` · “${t}”`);
  const note = said.join("") + (names ? ` · with ${names}` : "");
  if (reply.decision === "change") return `You changed it${note}`;
  if (reply.decision) return `${reply.decision === "approve" ? "You approved" : "You rejected this"}${note}`;
  if (reply.verdict === "request_changes") {
    const post = posts.find((p) => p.id === reply.post);
    return `You asked for changes${reply.spot ? ` on ${describeSpot(reply.spot, post)}` : ""}${note}`;
  }
  return reply.choice ? `You answered ${reply.choice}${note}` : `You answered${note || " with files"}`;
}
