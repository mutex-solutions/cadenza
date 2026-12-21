/** The version tabs over an artifact: work versions are numbered on their own, a decision is a named question tab. */
import type { PostView, QuestionView } from "@cadenza/app-transport/api";

type VersionPost = Pick<PostView, "id"> & Partial<Pick<PostView, "title" | "attachments">>;

export interface VersionTab {
  id: string;
  label: string;
  /** The work version's number; a decision has none. */
  n?: number;
}

const SHORT = 22;

/** Whether a post is a standalone decision (one decision attachment) rather than a version of the work. */
export function isDecisionPost(p: VersionPost): boolean {
  return p.attachments?.length === 1 && p.attachments[0]?.template === "decision";
}

function short(text: string): string {
  const t = text.trim().replace(/\s+/g, " ");
  return t.length > SHORT ? `${t.slice(0, SHORT - 1).trimEnd()}…` : t;
}

/** One tab per post, in order: "Version 2", or "? Purple sign" for an open decision and "✓ Purple sign" once answered. */
export function versionTabs(posts: readonly VersionPost[], questions: readonly Pick<QuestionView, "post_id" | "status">[] = []): VersionTab[] {
  let n = 0;
  return posts.map((p) => {
    if (!isDecisionPost(p)) return { id: p.id, label: `Version ${++n}`, n };
    const asked = questions.filter((q) => q.post_id === p.id);
    const answered = asked.length > 0 && asked.every((q) => q.status !== "open");
    return { id: p.id, label: `${answered ? "✓" : "?"} ${short(p.title || "Question")}` };
  });
}
