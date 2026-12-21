/** Which posts are questions to you, not work to show: an artifact holding only those has nothing to share. */
import type { LibraryItem, PostView } from "@cadenza/app-transport/api";

export function isQuestion(p: Pick<PostView, "question_only" | "attachments">): boolean {
  const template = p.attachments?.[0]?.template;
  return p.question_only ?? (p.attachments?.length === 1 && (template === "decision" || template === "options"));
}

/** An artifact whose every version is a question: there is nothing to share yet, so its menu has no Share. */
export function holdsOnlyQuestions(posts: readonly Pick<PostView, "question_only" | "attachments">[]): boolean {
  return posts.length > 0 && posts.every(isQuestion);
}

/** Older sources only identify the latest template, so fall back only for a single version. */
export function rowHoldsOnlyAQuestion(item: Pick<LibraryItem, "template" | "posts" | "question_only">): boolean {
  return item.question_only ?? ((item.template === "decision" || item.template === "options") && item.posts === 1);
}
