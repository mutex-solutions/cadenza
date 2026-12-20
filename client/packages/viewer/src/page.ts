import type { AttachmentView, PostViewer, ViewerOptions } from "./types.ts";

type RenderPost = (container: HTMLElement, attachments: AttachmentView[], opts: ViewerOptions) => PostViewer;

/**
 * Draws a copy's page (/p/ and /s/, internal/adapters/publicpage) with the
 * app's viewer: the attachments come from the page's #cz-post JSON, files
 * from the page's own /files/ path. The server's script-free drawing
 * (#cz-fallback) is removed only once the viewer has drawn, so a failure
 * leaves it in place. Returns whether the viewer drew.
 */
export function bootPage(doc: Document, renderPost: RenderPost): boolean {
  const data = doc.getElementById("cz-post");
  const box = doc.getElementById("cz-view");
  if (!data || !box) return false;
  try {
    const attachments = JSON.parse(data.textContent || "[]") as AttachmentView[];
    if (!Array.isArray(attachments) || attachments.length === 0) return false;
    const base = box.dataset.base ?? "";
    renderPost(box, attachments, {
      resolveFile: (sha) => Promise.resolve(`${base}/files/${encodeURIComponent(sha)}`),
      document: doc,
    });
  } catch {
    box.replaceChildren();
    return false;
  }
  doc.getElementById("cz-fallback")?.remove();
  box.hidden = false;
  return true;
}
