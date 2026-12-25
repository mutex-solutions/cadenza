import { RECENT_KEY, dropPictureSpace, linkOpened, pagesOf, parseRecent, rememberOpened, serializeRecent } from "@cadenza/app-state";
import { pagesInAddress } from "./address.ts";
import type { AttachmentView, PostViewer, ViewerOptions } from "./types.ts";

type RenderPost = (container: HTMLElement, attachments: AttachmentView[], opts: ViewerOptions) => PostViewer;

const RUNS = /^(|module|(text|application)\/(x-)?(java|ecma)script)$/i;

/** Whether a webpage has scripts that run in the app, which loads none from elsewhere. */
function hasScripts(html: string): boolean {
  const doc = new DOMParser().parseFromString(html, "text/html");
  return (
    [...doc.querySelectorAll("script:not([src])")].some((s) => RUNS.test(s.getAttribute("type")?.trim() ?? "") && s.textContent?.trim()) ||
    [...doc.querySelectorAll("*")].some((el) => el.getAttributeNames().some((name) => name.startsWith("on") && name in el))
  );
}

/**
 * Draws a copy's page (/p/ and /s/) with the app's viewer and returns whether it drew. The server's script-free
 * drawing (#cz-fallback) is removed only once the viewer has drawn, so a failure leaves it in place.
 */
export function bootPage(doc: Document, renderPost: RenderPost): boolean {
  const data = doc.getElementById("cz-post");
  const box = doc.getElementById("cz-view");
  if (!data || !box) return false;
  try {
    const attachments = JSON.parse(data.textContent || "[]") as AttachmentView[];
    if (!Array.isArray(attachments) || attachments.length === 0) return false;
    const base = box.dataset.base ?? "";
    const first = attachments.map((a) => pagesOf(a.data)[0]?.id).find(Boolean);
    // A copy holds every page; its address can name one of them.
    const pages = first ? pagesInAddress({ first, viewer: () => viewer, missing: "Page not in this copy." }) : undefined;
    const viewer: PostViewer = renderPost(box, attachments, {
      resolveFile: (sha) => Promise.resolve(`${base}/files/${encodeURIComponent(sha)}`),
      document: doc,
      // This page's policy keeps a webpage's scripts from running.
      pageNote: (html) => (hasScripts(html) ? "Parts of this page work only in Cadenza." : undefined),
      ...(pages ? { pages: pages.host } : {}),
    });
  } catch {
    box.replaceChildren();
    return false;
  }
  doc.getElementById("cz-fallback")?.remove();
  box.hidden = false;
  return true;
}

/**
 * Lets the pictures the server drew have their own size once they are there: what the copy says of it only keeps
 * their place. Call it before the viewer draws, which does this for its own.
 */
export function ownSizes(doc: Document): void {
  for (const img of doc.querySelectorAll<HTMLImageElement>("main img[width]"))
    if (img.complete && img.naturalWidth) dropPictureSpace(img);
    else img.addEventListener("load", () => dropPictureSpace(img), { once: true });
}

/** The part of EventSource the page uses. */
interface Stream {
  readonly readyState: number;
  addEventListener(type: string, listener: (e: MessageEvent) => void): void;
  close(): void;
}

const CLOSED = 2; // EventSource.CLOSED
const RETRY_MS = 5_000;
const RETRY_MAX_MS = 60_000;

/**
 * Follows changes to a copy sent to the signed-in reader (/s/), so the page drops its content as soon as the
 * sender takes it back, and is loaded again when an admin takes it or one of its files down. It hears of changes
 * from the moment the server read the copy. A browser gives up for good when a new connection gets an error for an
 * answer (a server that restarts, too many connections): then the page connects again, and asks for what it missed.
 * Does nothing on a page with nothing to follow.
 */
export function watchPage(doc: Document, open: (url: string) => Stream, reload: () => void): void {
  const box = doc.getElementById("cz-view");
  const copy = box?.dataset.copy;
  if (!box || !copy) return;
  let { after } = box.dataset;
  let wait = RETRY_MS;
  const follow = () => {
    const stream = open("/api/v1/events/stream" + (after ? `?after=${after}` : ""));
    const heard = (e: MessageEvent) => {
      after = e.lastEventId || after;
    };
    stream.addEventListener("open", () => {
      wait = RETRY_MS;
    });
    stream.addEventListener("error", () => {
      if (stream.readyState !== CLOSED) return; // the browser connects again by itself
      setTimeout(follow, wait);
      wait = Math.min(wait * 2, RETRY_MAX_MS);
    });
    stream.addEventListener("ready", heard);
    // The server can't say what changed since: the page as it is now can.
    stream.addEventListener("reset", () => {
      stream.close();
      reload();
    });
    stream.addEventListener("change", (e) => {
      heard(e);
      let ev: { kind?: string; ref?: string };
      try {
        ev = JSON.parse(String(e.data)) as typeof ev;
      } catch {
        return;
      }
      if (ev.ref !== copy || (ev.kind !== "copy.taken_back" && ev.kind !== "shared.changed")) return;
      stream.close();
      if (ev.kind === "copy.taken_back") return takenBack(doc);
      // Not left on the screen while the page loads, or when it can't.
      doc.querySelector("main")?.replaceChildren();
      reload();
    });
  };
  follow();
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

/**
 * Keeps the copy this page shows in the browser's Recently viewed, which the web app on this server lists. Storage
 * that is blocked or full keeps nothing.
 */
export function rememberPage(doc: Document, url: string, storage: Pick<Storage, "getItem" | "setItem">, now = Date.now()): void {
  const title = doc.querySelector("main h1")?.textContent?.trim() ?? "";
  const opened = linkOpened(url, title);
  if (!opened) return;
  try {
    const list = rememberOpened(parseRecent(storage.getItem(RECENT_KEY)), { ...opened, openedAt: now });
    storage.setItem(RECENT_KEY, serializeRecent(list));
  } catch {
    // Nothing kept.
  }
}
