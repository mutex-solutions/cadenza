import type { QuestionView, ReplyView, ThreadView } from "@cadenza/app-transport/api";

/** An answer you sent: the agent may not have picked it up yet, so it can be taken back. */
export interface AnsweredCard {
  question: QuestionView;
  reply: ReplyView;
  /** True while the agent has not picked it up (plan R32, reply-take-back). */
  canTakeBack: boolean;
}

/** The request cards on an artifact, in the order they show above its body (plan §5.4). */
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

/**
 * Which cards an artifact shows. Cards only appear when an agent asks (R32):
 * an open review, open questions, then your recent answers, so you can see
 * whether the agent has them and take one back while it hasn't.
 */
export function artifactCards(view: ThreadView, postId?: string): ArtifactCards {
  const latestPost = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const shown = postId ?? latestPost;
  // A question belongs to one version (round 1 #15); one about no version belongs to the latest.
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
    cards.push({ question: q, reply, canTakeBack: !reply.delivered });
  }
  return cards.sort((a, b) => b.reply.created_at - a.reply.created_at);
}

/** What an answered card says you sent: "You approved", "You answered Retry once · “note”". */
export function answerSummary(reply: ReplyView): string {
  if (reply.verdict === "approve") return "You approved";
  if (reply.verdict === "request_changes") return reply.text ? `You asked for changes · “${reply.text}”` : "You asked for changes";
  const note = reply.text ? ` · “${reply.text}”` : "";
  return reply.choice ? `You answered ${reply.choice}${note}` : `You answered${note || " with files"}`;
}
