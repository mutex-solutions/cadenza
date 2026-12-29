// What a library row says about the artifact itself (its kind line, thumbnail and access line),
// from the artifact's kind and template rather than its thread state.
import { serverNow } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { ALL_AGENTS, NO_AGENT, TITLE_ONLY } from "../artifact/accessSign.ts";
import { isOriginal } from "../sharing/theirRow.ts";

/** Your own upload or canvas (the server says author "owner"; groups.author "yours"). */
export function isOwn(it: Pick<LibraryItem, "author" | "groups">): boolean {
  return it.groups?.author === "yours" || it.author === "owner" || it.author === "yours";
}

/** A library item with the row fields the server sends: template, files, canvas_version, access, public… */
export type RowItem = LibraryItem;

const TEMPLATE_LABELS: Record<string, string> = {
  "ui-change": "Before & after",
  "test-report": "Test report",
  options: "Options",
  "perf-compare": "Before & after, in numbers",
  "data-report": "Data report",
  "design-review": "Design notes",
  plan: "Plan",
  research: "Notes",
  incident: "Incident",
  "release-notes": "Release notes",
  experiment: "Experiment",
  "bug-fix": "Bug fix",
  "code-change": "Code change",
  "feature-demo": "Feature demo",
  progress: "Progress",
  // A post laid out in pages without a template.
  "@pages": "Pages",
};

/** A template id as the row names it: "Before & after"; an unknown id reads as words. */
export function templateLabel(id: string): string {
  const known = TEMPLATE_LABELS[id];
  if (known) return known;
  const words = id.replace(/[-_]+/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : "";
}

/** Which version it is: as published for a canvas, else as the version tabs count. */
export const versionOf = (it: RowItem): number => (it.kind === "canvas" && it.canvas_version) || it.posts - (it.question_posts ?? 0);

const FOUND_IN: Record<string, string> = {
  text: "Found in the text",
  question: "Found in a question",
  answer: "Found in what you wrote",
  reply: "Found in the agent’s reply",
};

/**
 * Where a search found its words inside the artifact: "Found on page “Plan”", "Found in what you wrote". Empty without
 * a search, when the title shows the words, and from a server that doesn't say.
 * @internal Exported for its tests.
 */
export function rowFound(it: RowItem): string {
  const f = it.found;
  if (!f) return "";
  // Others may have written it.
  if (f.in === "answer" && isOriginal(it)) return "Found in an answer";
  if (f.in === "text" && f.page_title) return `Found on page “${f.page_title}”`;
  return FOUND_IN[f.in] ?? "";
}

/** The version a search found its words in, which the row opens; undefined when they are somewhere else. */
export function foundVersion(it: Pick<LibraryItem, "found">): string | undefined {
  return it.found?.in === "text" ? it.found.post : undefined;
}

/** What a row's thumbnail shows. */
type RowThumb = { kind: "image"; url: string } | { kind: "ext"; label: string } | { kind: "bars" } | { kind: "canvas" } | { kind: "text" };

const BAR_TEMPLATES = new Set(["data-report", "perf-compare", "experiment"]);

/** The thumbnail on the right of a row. A picture that could not load (its link ran out, offline) gives way to the file's type. */
export function rowThumb(it: RowItem, failedUrl?: string): RowThumb {
  if (it.thumb_url && it.thumb_url !== failedUrl) return { kind: "image", url: it.thumb_url };
  const f = it.files;
  if (it.kind === "upload" || (f && !it.template))
    return { kind: "ext", label: f ? (f.count > 1 ? String(f.count) : f.ext.toUpperCase()) : "FILE" };
  if (it.kind === "canvas") return { kind: "canvas" };
  return it.template && BAR_TEMPLATES.has(it.template) ? { kind: "bars" } : { kind: "text" };
}

/**
 * The public sign of a row now: open while anybody can open a page of it, and the agent that made the page, if one did.
 * A page ends without a word from the server, so the row looks at the clock.
 */
export function publicSign(
  it: Pick<LibraryItem, "public" | "public_until" | "published_by">,
  now: number = serverNow(),
): { open: boolean; by?: LibraryItem["published_by"] } {
  if (it.public_until && it.public_until <= now) return { open: false };
  return { open: !!it.public || !!it.published_by, by: it.published_by };
}

/** Which agents can read an artifact: "Only you", "Agents on vm0 + 2 more". */
export function accessLabel(it: RowItem): string {
  const a = it.access;
  if (!a) return "";
  // A canvas without a version was never published: it is only yours.
  if (it.unpublished && it.canvas_version !== 0) return NO_AGENT;
  const extra = a.grants ? ` + ${a.grants} more` : "";
  if (a.mode === "all") return ALL_AGENTS;
  if (a.mode === "level") return `Access level${extra}`;
  if (a.mode === "machine") return `Agents on ${a.machine ?? "a CLI"}${extra}`;
  if (a.mode === "creator") return `Only the agent that made it${extra}`;
  // Older servers say who reads the text, but not whether the title appears in agents' lists.
  const unknown = it.kind === "canvas" && it.canvas_version && a.title_only === undefined;
  const alone = a.title_only ? TITLE_ONLY : unknown ? "No agent can read the text" : "Only you";
  if (!a.grants || !a.first_grant) return alone;
  const first = a.first_grant.charAt(0).toUpperCase() + a.first_grant.slice(1);
  return a.grants > 1 ? `${first} + ${a.grants - 1} more` : first;
}

/**
 * What waits for you on this row, or null: mentions before reviews, questions and requests. It names the agent even under a
 * session heading, so the row reads on its own.
 */
export function rowNeed(it: RowItem): { text: string; icon: "needs" | "key" | "share" | "users" } | null {
  // Who can only view somebody else's artifact answers nothing in it.
  if (isOriginal(it) && it.role !== "edit") return null;
  if (it.review_mentions) return { text: "Review mentions", icon: "users" };
  // A server before 0.3.5 doesn't say who asks.
  const who = agentLabel(it.asked_by ?? it.agent);
  // A review waits for your verdict. A finished thread ("ready", from `cadenza done`) wants your OK only while the
  // server says it needs you; once you've answered, it's just finished.
  if (it.wants_ok || (it.status === "ready" && (it.needs_you || it.open_questions > 0)))
    return { text: `${who} wants your OK`, icon: "needs" };
  if (it.open_questions > 0) return { text: `${who} asks a question`, icon: "needs" };
  // The row says who asks, not whether it is to read or to edit.
  if (it.wants_read) return { text: `${agentLabel(it.wants_read)} asks for access`, icon: "key" };
  // To a public server or to one person: the row isn't told which, so it claims neither.
  if (it.wants_publish) return { text: `${agentLabel(it.wants_publish)} wants to share`, icon: "share" };
  if (it.needs_you)
    return it.author === "shared" && !isOriginal(it)
      ? { text: "Wants to share with you", icon: "users" }
      : { text: "Needs you", icon: "needs" };
  return null;
}

/** Your verdict on a row nothing waits on: "Approved", or "".  */
export function rowVerdict(it: RowItem): string {
  return it.status === "approved" && !rowNeed(it) ? "Approved" : "";
}
