/** The version tabs over an artifact: work versions are numbered on their own and titled, a decision is a named question tab. */
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { isQuestion } from "../sharing/questions.ts";

type VersionPost = Pick<PostView, "id"> & Partial<Pick<PostView, "title" | "summary" | "attachments" | "question_only">>;

interface VersionTab {
  id: string;
  label: string;
  /** The work version's number; a decision has none. */
  n?: number;
}

const SHORT = 22;
/** A version's title has room for a few words next to its number. */
const TITLE = 30;

/** Whether a post is a question to you (a decision, or options an agent asks about) rather than a version of the work. */
function isDecisionPost(p: VersionPost): boolean {
  return isQuestion({ question_only: p.question_only, attachments: p.attachments ?? [] });
}

function short(text: string, max = SHORT): string {
  const t = text.trim().replace(/\s+/g, " ");
  return t.length > max ? `${t.slice(0, max - 1).trimEnd()}…` : t;
}

/** The first line of the agent's summary as plain words: Markdown marks and the closing full stop go. */
function firstLine(summary: string): string {
  const line = summary.split("\n").find((l) => /[\p{L}\p{N}]/u.test(l)) ?? "";
  return line
    .replace(/^\s*(#{1,6}|[-*+>]|\d+[.)])\s+/, "")
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[*_`~]/g, "")
    .trim()
    .replace(/\.$/, "");
}

/** A version's own title without a leading "Version 2:" or "Round 2". */
function ownTitle(p: VersionPost): string {
  return (p.title ?? "").trim().replace(/^(version|round)\s*\d+\s*(?:[:·–—-]\s*|$)/i, "");
}

/**
 * What a work version is called next to its number: its own title when that tells it apart (not the artifact's title,
 * not a title other versions share), else the first line of the agent's summary.
 */
function versionTitle(p: VersionPost, taken: ReadonlySet<string>): string {
  const own = ownTitle(p);
  if (own && !taken.has(own.toLowerCase())) return short(own, TITLE);
  return short(firstLine(p.summary ?? ""), TITLE);
}

/**
 * One tab per post, in order: "Version 2 · Layout options" (just "Version 2" when it has no title of its own), or
 * "? Purple sign" for an open decision and "✓ Purple sign" once answered.
 */
export function versionTabs(
  posts: readonly VersionPost[],
  questions: readonly Pick<QuestionView, "post_id" | "status">[] = [],
  artifactTitle = "",
): VersionTab[] {
  const seen = new Set<string>();
  const taken = new Set([artifactTitle.trim().toLowerCase()]);
  for (const p of posts) {
    if (isDecisionPost(p)) continue;
    const own = ownTitle(p).toLowerCase();
    if (seen.has(own)) taken.add(own);
    seen.add(own);
  }
  let n = 0;
  return posts.map((p) => {
    if (!isDecisionPost(p)) {
      const title = versionTitle(p, taken);
      return { id: p.id, label: title ? `Version ${++n} · ${title}` : `Version ${++n}`, n };
    }
    const asked = questions.filter((q) => q.post_id === p.id);
    const answered = asked.length > 0 && asked.every((q) => q.status !== "open");
    return { id: p.id, label: `${answered ? "✓" : "?"} ${short(p.title || "Question")}` };
  });
}

/** The work version a post is, counted without the questions between; a question has none. */
export function workVersion(posts: readonly VersionPost[], id: string | undefined): number | undefined {
  return versionTabs(posts).find((t) => t.id === id)?.n;
}
