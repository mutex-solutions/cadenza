// What the page an artifact is shown in gets of a post.
import { drawingNotice } from "@cadenza/app-state/drawingNotice";
import type { PostView } from "@cadenza/app-transport/api";
import type { HostPost } from "./bridge";

/** Only the displayed version crosses the bridge. Copies never name a maker. */
export function hostPosts(
  post?: (HostPost & Pick<PostView, "made_by" | "summary">) | null,
  kind?: string,
  canEdit?: boolean,
  staticBlocks = false,
): HostPost[] {
  if (!post) return [];
  const { id, title, lang, summary_html, attachments } = post;
  if (kind !== "drawing")
    return [{ id, title, lang, summary_html, attachments, ...(staticBlocks && attachments.length ? { staticBlocks } : {}) }];
  // What somebody wrote beside a drawing has both; the words inside it have no HTML, and in a copy no source.
  const words = post.summary && summary_html ? { summary_html } : { summary: post.summary };
  const first = attachments[0]?.file;
  if (first?.type.startsWith("image/")) {
    return [
      {
        id,
        title,
        lang,
        seq: post.seq,
        attachments,
        ...words,
        drawing: true,
        notice: canEdit ? "Edit on the web" : undefined,
      },
    ];
  }
  const notice = drawingNotice(canEdit === undefined ? undefined : post.made_by?.agent);
  return [{ id, title, lang, attachments: [], summary_html, ...words, notice }];
}
