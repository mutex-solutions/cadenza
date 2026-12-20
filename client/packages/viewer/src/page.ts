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

/** The part of EventSource the page uses. */
interface Stream {
  addEventListener(type: string, listener: (e: MessageEvent) => void): void;
  close(): void;
}

/**
 * Follows the signed-in reader's changes on a copy sent to them (/s/, where
 * #cz-view has data-copy): when the sender takes it back, the page drops its
 * content at once instead of keeping it until a reload. Returns the stream,
 * or null on a page that has none to follow.
 */
export function watchPage(doc: Document, open: (url: string) => Stream): Stream | null {
  const box = doc.getElementById("cz-view");
  const copy = box?.dataset.copy;
  if (!box || !copy) return null;
  const stream = open("/api/v1/events/stream");
  stream.addEventListener("change", (e) => {
    let ev: { kind?: string; ref?: string };
    try {
      ev = JSON.parse(String(e.data)) as typeof ev;
    } catch {
      return;
    }
    if (ev.kind !== "copy.taken_back" || ev.ref !== copy) return;
    stream.close();
    takenBack(doc);
  });
  return stream;
}

/** Replaces the copy on the page with a note that it was taken back. */
function takenBack(doc: Document): void {
  const main = doc.querySelector("main");
  if (!main) return;
  const h1 = doc.createElement("h1");
  h1.textContent = "This was taken back";
  const p = doc.createElement("p");
  p.textContent = "Whoever shared it with you took it back. Nothing of it stays here.";
  main.replaceChildren(h1, p);
  doc.title = "Taken back · Cadenza";
}
