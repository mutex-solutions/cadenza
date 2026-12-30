/** The version tabs over an artifact: work versions are numbered on their own and titled, a decision is a named question tab. */
import { seenLetters } from "@cadenza/app-transport";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { isQuestion } from "../sharing/questions.ts";

type VersionPost = Pick<PostView, "id"> &
  Partial<Pick<PostView, "seq" | "title" | "summary" | "attachments" | "question_only" | "restored_from">>;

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
export function isDecisionPost(p: VersionPost): boolean {
  return isQuestion({ question_only: p.question_only, attachments: p.attachments ?? [] });
}

function short(text: string, max = SHORT): string {
  const t = text.trim().replace(/\s+/g, " ");
  const letters = seenLetters(t);
  return letters.length > max
    ? `${letters
        .slice(0, max - 1)
        .join("")
        .trimEnd()}…`
    : t;
}

/** A version's title cut to fit, at the end of a word when one ends in its second half. */
function shortTitle(text: string): string {
  const t = text.trim().replace(/\s+/g, " ");
  const letters = seenLetters(t);
  if (letters.length <= TITLE) return t;
  const cut = letters.slice(0, TITLE - 1).join("");
  const space = cut.lastIndexOf(" ");
  return `${(letters[TITLE - 1] === " " || space < cut.length / 2 ? cut : cut.slice(0, space)).replace(/[\s,;:.–—-]+$/, "")}…`;
}

/** The Markdown a filled template opens with: its first text or callout (the summary, verdict or headline). */
function templateLead(data: unknown): string {
  const slots = (data as { slots?: unknown } | null | undefined)?.slots;
  for (const slot of Array.isArray(slots) ? (slots as { block?: unknown; value?: unknown }[]) : []) {
    if (slot?.block !== "text" && slot?.block !== "callout") continue;
    const value = slot.value as { md?: unknown; text?: { md?: unknown } } | null | undefined;
    const md = slot.block === "text" ? value?.md : value?.text?.md;
    if (typeof md === "string" && md.trim()) return md;
  }
  return "";
}

/** What the agent said about a version: the post's summary, else what its template opens with. */
function summaryOf(p: VersionPost): string {
  if (p.summary?.trim()) return p.summary;
  for (const a of p.attachments ?? []) {
    const lead = templateLead(a.data);
    if (lead) return lead;
  }
  return "";
}

/** The first line of the agent's summary as plain words: Markdown marks and the closing full stop go. */
function firstLine(summary: string): string {
  const line = summary.split("\n").find((l) => /[\p{L}\p{N}]/u.test(l)) ?? "";
  return line
    .slice(0, 4096)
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
 * not a title other versions share), else the first line of the agent's summary, unless the version beside it says the same.
 */
function versionTitle(p: VersionPost, taken: ReadonlySet<string>): string {
  const own = ownTitle(p);
  if (own && !taken.has(own.toLowerCase())) return shortTitle(own);
  return shortTitle(firstLine(summaryOf(p)));
}

/**
 * One tab per post, in order: "Version 2 · Layout options" (just "Version 2" when nothing tells it from its neighbours), or
 * "? Purple sign" for an open decision and "✓ Purple sign" once answered. One that was put back says which it repeats:
 * "Version 4 · restored from version 1".
 */
export function versionTabs(
  posts: readonly VersionPost[],
  questions: readonly Pick<QuestionView, "post_id" | "status">[] = [],
  artifactTitle = "",
  kind?: string,
): VersionTab[] {
  const seen = new Set<string>();
  const taken = new Set([artifactTitle.trim().toLowerCase()]);
  for (const p of posts) {
    if (isDecisionPost(p) || p.restored_from) continue;
    const own = ownTitle(p).toLowerCase();
    if (seen.has(own)) taken.add(own);
    seen.add(own);
  }
  const works = posts.filter((p) => !isDecisionPost(p));
  const titles = works.map((p) => (kind === "drawing" || p.restored_from ? "" : versionTitle(p, taken)));
  let n = 0;
  const numbers = new Map<number | undefined, number>();
  return posts.map((p) => {
    if (!isDecisionPost(p)) {
      const from = p.restored_from && numbers.get(p.restored_from);
      const own = titles[n] === titles[n - 1] || titles[n] === titles[n + 1] ? "" : titles[n];
      const title = from ? `restored from version ${from}` : own;
      numbers.set(p.seq, n + 1);
      return { id: p.id, label: title ? `Version ${++n} · ${title}` : `Version ${++n}`, n };
    }
    const asked = questions.filter((q) => q.post_id === p.id);
    const answered = asked.length > 0 && asked.every((q) => q.status !== "open");
    return { id: p.id, label: `${answered ? "✓" : "?"} ${short(p.title || "Question")}` };
  });
}

/** Match the file's title: a rename applies to the latest version. */
export function exportTitle(current: string, posts: readonly (VersionPost & { seq: number })[], version?: number): string {
  if (!version || !posts.some((p) => p.seq > version && !isDecisionPost(p))) return current;
  return posts.find((p) => p.seq === version)?.title || current;
}

/** The work version a post is, counted without the questions between; a question has none. */
export function workVersion(posts: readonly VersionPost[], id: string | undefined): number | undefined {
  return versionTabs(posts).find((t) => t.id === id)?.n;
}

/** Says that a newer version arrived while you stay on the one with your questions. */
export function newerLine(posts: readonly VersionPost[], id: string): string {
  const n = workVersion(posts, id);
  return n ? `Version ${n} is here` : "A new question is here";
}

/** The work version a post is, or for a decision the one before it (0 when none); without an id, the latest. */
export function versionOnScreen(posts: readonly VersionPost[], id?: string): number {
  let n = 0;
  for (const t of versionTabs(posts)) {
    if (t.n) n = t.n;
    if (t.id === id) break;
  }
  return n;
}
