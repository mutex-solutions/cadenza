/**
 * A question an agent asks on its own starts an artifact that is named after it and holds it again as its first part.
 * With the card that asks it, one question would stand on the page three times: here is what leaves it out.
 */
import type { PostView, QuestionView, ReplyView } from "@cadenza/app-transport/api";
import { plainText } from "./wording.ts";

/** Only the words: a title keeps the marks of Markdown, which the question on the page has lost. */
const bare = (text: string) => text.replace(/[`*_]/g, "").replace(/\s+/g, " ").trim();

/** Whether the artifact's title right above the card is the whole question already. */
export function titleAsks(q: QuestionView, title: string | undefined): boolean {
  return !!title && bare(plainText(q.ask_html || q.text_html)) === bare(title);
}

/** Only these have a card: a question that another one replaced has none. */
const SHOWN = ["open", "answered", "withdrawn"];

interface Slot {
  name?: string;
  value?: unknown;
}

const htmlOf = (value: unknown): string => {
  const html = (value as { html?: unknown } | null | undefined)?.html;
  return typeof html === "string" ? html : "";
};

/** The version without the part "Decision", where its card asks just that. A part with a comment or a question on it stays. */
export function withoutAskedPart<P extends Pick<PostView, "id" | "attachments">>(
  post: P,
  questions: readonly QuestionView[],
  replies: readonly ReplyView[],
): P {
  const asked = questions
    .filter((q) => q.post_id === post.id && !q.at && SHOWN.includes(q.status))
    .map((q) => bare(plainText(q.text_html)));
  if (!asked.length) return post;
  const attachments = post.attachments.map((a) => {
    const slots = (a.data as { slots?: Slot[] } | null | undefined)?.slots;
    if (a.template !== "decision" || !Array.isArray(slots) || slots.length < 2) return a;
    const said = bare(plainText(htmlOf(slots.find((s) => s.name === "what")?.value))).replace(/…$/, "");
    const used =
      replies.some((r) => r.post === post.id && r.spot?.attachment === a.index && r.spot.block === "what") ||
      questions.some((q) => q.post_id === post.id && q.at?.attachment === a.index && q.at.block === "what");
    if (!said || used || !asked.some((text) => text.startsWith(said))) return a;
    return { ...a, data: { ...(a.data as object), slots: slots.filter((s) => s.name !== "what") } };
  });
  return attachments.some((a, i) => a !== post.attachments[i]) ? { ...post, attachments } : post;
}
